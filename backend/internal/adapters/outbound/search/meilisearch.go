package search

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/rs/zerolog"

	"github.com/yedi2309/bravohome-ai/backend/internal/application/dto"
	"github.com/yedi2309/bravohome-ai/backend/internal/application/ports/out"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain/entity"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain/vo"
	"github.com/yedi2309/bravohome-ai/backend/internal/shared"
)

// DefaultDebounce es la espera tras la última mutación antes de reindexar.
const DefaultDebounce = 2 * time.Second

// MeilisearchOptions configura el adaptador.
type MeilisearchOptions struct {
	Host     string
	APIKey   string
	Index    string
	MaxHits  int
	Debounce time.Duration
	// Timeout de cada petición HTTP (0 = 10s).
	Timeout time.Duration
	// TaskTimeout acota la espera a que Meilisearch procese una tarea (0 = 30s).
	TaskTimeout time.Duration
}

// ValidateHost aplica la política TLS: https obligatorio salvo para
// loopback y redes privadas (RFC 1918 / RFC 4193), porque la API key viaja
// en cada petición. Es la misma regla que valida la configuración.
func ValidateHost(host string) error {
	u, err := url.Parse(host)
	if err != nil || u.Host == "" {
		return errors.New("meilisearch: invalid host URL")
	}
	switch u.Scheme {
	case "https":
		return nil
	case "http":
	default:
		return errors.New("meilisearch: scheme must be http or https")
	}
	h := u.Hostname()
	if h == "localhost" {
		return nil
	}
	if ip := net.ParseIP(h); ip != nil && (ip.IsLoopback() || ip.IsPrivate()) {
		return nil
	}
	return errors.New("meilisearch: https is required for non-local hosts")
}

// MeilisearchAdapter implementa out.SearchEngine sobre la API REST de
// Meilisearch.
//
//   - Cada documento lleva group_id y toda búsqueda filtra por él: una
//     colección nunca ve resultados de otra.
//   - Escucha entity.mutation y location.mutation del bus y reindexa la
//     colección afectada tras DefaultDebounce sin nuevas mutaciones. El
//     reindexado sube todos los documentos con una revisión nueva y poda los
//     de revisiones anteriores (entidades borradas).
//   - La primera búsqueda de una colección tras arrancar la indexa antes de
//     consultar, para no depender de un indexado inicial global.
type MeilisearchAdapter struct {
	opts     MeilisearchOptions
	base     string
	client   *http.Client
	entities out.EntityRepository
	tags     out.TagRepository
	log      zerolog.Logger

	setupMu sync.Mutex
	ready   bool

	mu      sync.Mutex
	timers  map[vo.TenantID]*time.Timer
	indexed map[vo.TenantID]bool
	closed  bool
	unsub   []func()

	ctx    context.Context
	cancel context.CancelFunc
	wg     sync.WaitGroup
}

var _ out.SearchEngine = (*MeilisearchAdapter)(nil)

// NewMeilisearch crea el adaptador y, si bus no es nil, se suscribe a las
// mutaciones de entidades.
func NewMeilisearch(opts MeilisearchOptions, entities out.EntityRepository, tags out.TagRepository, bus out.EventPublisher, log zerolog.Logger) (*MeilisearchAdapter, error) {
	if err := ValidateHost(opts.Host); err != nil {
		return nil, err
	}
	if strings.TrimSpace(opts.Index) == "" {
		return nil, errors.New("meilisearch: index is required")
	}
	if opts.MaxHits <= 0 {
		opts.MaxHits = 1000
	}
	if opts.Debounce <= 0 {
		opts.Debounce = DefaultDebounce
	}
	if opts.Timeout <= 0 {
		opts.Timeout = 10 * time.Second
	}
	if opts.TaskTimeout <= 0 {
		opts.TaskTimeout = 30 * time.Second
	}
	ctx, cancel := context.WithCancel(context.Background())
	a := &MeilisearchAdapter{
		opts: opts, base: strings.TrimRight(opts.Host, "/"), entities: entities, tags: tags, log: log,
		client: &http.Client{
			Timeout: opts.Timeout,
			// Sin redirecciones: la API key no debe viajar a otro host.
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		},
		timers: make(map[vo.TenantID]*time.Timer), indexed: make(map[vo.TenantID]bool),
		ctx: ctx, cancel: cancel,
	}
	if bus != nil {
		// tag.mutation: renombrar una etiqueta cambia el texto de sus entidades.
		for _, t := range []out.Topic{out.TopicEntityMutation, out.TopicLocationMutation, out.TopicTagMutation} {
			a.unsub = append(a.unsub, bus.Subscribe(t, func(e out.Event) { a.schedule(e.Tenant) }))
		}
	}
	return a, nil
}

// --- API HTTP -------------------------------------------------------------------

type apiError struct {
	Status  int
	Code    string `json:"code"`
	Message string `json:"message"`
}

func (e *apiError) Error() string {
	return fmt.Sprintf("meilisearch: %d %s: %s", e.Status, e.Code, e.Message)
}

func (a *MeilisearchAdapter) do(ctx context.Context, method, path string, body, dst any) error {
	var r io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return err
		}
		r = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, a.base+path, r)
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	if a.opts.APIKey != "" {
		req.Header.Set("Authorization", "Bearer "+a.opts.APIKey)
	}
	res, err := a.client.Do(req)
	if err != nil {
		return fmt.Errorf("meilisearch: %w", err)
	}
	defer func() { _ = res.Body.Close() }()
	data, err := io.ReadAll(io.LimitReader(res.Body, 32<<20))
	if err != nil {
		return fmt.Errorf("meilisearch: read: %w", err)
	}
	if res.StatusCode >= 300 {
		e := &apiError{Status: res.StatusCode}
		_ = json.Unmarshal(data, e)
		return e
	}
	if dst != nil {
		if err := json.Unmarshal(data, dst); err != nil {
			return fmt.Errorf("meilisearch: decode: %w", err)
		}
	}
	return nil
}

type taskRef struct {
	TaskUID int64 `json:"taskUid"`
}

type task struct {
	Status string `json:"status"`
	Error  *struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
}

// wait espera a que una tarea asíncrona termine.
func (a *MeilisearchAdapter) wait(ctx context.Context, ref taskRef) error {
	ctx, cancel := context.WithTimeout(ctx, a.opts.TaskTimeout)
	defer cancel()
	delay := 10 * time.Millisecond
	for {
		var t task
		if err := a.do(ctx, http.MethodGet, fmt.Sprintf("/tasks/%d", ref.TaskUID), nil, &t); err != nil {
			return err
		}
		switch t.Status {
		case "succeeded":
			return nil
		case "failed", "canceled":
			if t.Error != nil {
				return fmt.Errorf("meilisearch: task %d %s: %s", ref.TaskUID, t.Error.Code, t.Error.Message)
			}
			return fmt.Errorf("meilisearch: task %d %s", ref.TaskUID, t.Status)
		}
		select {
		case <-ctx.Done():
			return fmt.Errorf("meilisearch: task %d: %w", ref.TaskUID, ctx.Err())
		case <-time.After(delay):
		}
		delay = min(delay*2, 250*time.Millisecond)
	}
}

func (a *MeilisearchAdapter) indexPath(suffix string) string {
	return "/indexes/" + url.PathEscape(a.opts.Index) + suffix
}

// setup crea el índice y fija los atributos filtrables (idempotente).
func (a *MeilisearchAdapter) setup(ctx context.Context) error {
	a.setupMu.Lock()
	defer a.setupMu.Unlock()
	if a.ready {
		return nil
	}
	var ref taskRef
	err := a.do(ctx, http.MethodPost, "/indexes", map[string]string{"uid": a.opts.Index, "primaryKey": "id"}, &ref)
	if err != nil {
		return err
	}
	if err := a.wait(ctx, ref); err != nil && !strings.Contains(err.Error(), "index_already_exists") {
		return err
	}
	settings := map[string]any{
		"filterableAttributes": []string{"group_id", "rev"},
		"searchableAttributes": []string{
			"name", "asset_id", "manufacturer", "model_number", "serial_number",
			"description", "notes", "purchase_from", "fields", "tags",
		},
	}
	if err := a.do(ctx, http.MethodPatch, a.indexPath("/settings"), settings, &ref); err != nil {
		return err
	}
	if err := a.wait(ctx, ref); err != nil {
		return err
	}
	a.ready = true
	return nil
}

// --- Documentos -----------------------------------------------------------------

// Document es la forma indexada de una entidad.
type Document struct {
	ID           string   `json:"id"`
	GroupID      string   `json:"group_id"`
	Rev          int64    `json:"rev"`
	Name         string   `json:"name"`
	AssetID      string   `json:"asset_id,omitempty"`
	Description  string   `json:"description,omitempty"`
	Manufacturer string   `json:"manufacturer,omitempty"`
	ModelNumber  string   `json:"model_number,omitempty"`
	SerialNumber string   `json:"serial_number,omitempty"`
	Notes        string   `json:"notes,omitempty"`
	PurchaseFrom string   `json:"purchase_from,omitempty"`
	Fields       []string `json:"fields,omitempty"`
	Tags         []string `json:"tags,omitempty"`
}

func toDocument(e entity.Entity, rev int64, tags []string) Document {
	d := Document{
		ID: e.ID.String(), GroupID: e.GroupID.String(), Rev: rev, Name: e.Name, Description: e.Description,
		Manufacturer: e.Manufacturer, ModelNumber: e.ModelNumber, SerialNumber: e.SerialNumber,
		Notes: e.Notes, PurchaseFrom: e.Purchase.From, Tags: tags,
	}
	if !e.AssetID.IsZero() {
		d.AssetID = e.AssetID.String()
	}
	for _, f := range e.Fields {
		if f.Type == entity.FieldText && f.TextValue != "" {
			d.Fields = append(d.Fields, f.TextValue)
		}
	}
	return d
}

// tagNames devuelve el nombre de cada etiqueta de la colección.
func (a *MeilisearchAdapter) tagNames(ctx context.Context, tenant vo.TenantID) (map[vo.ID]string, error) {
	out := map[vo.ID]string{}
	if a.tags == nil {
		return out, nil
	}
	tags, err := a.tags.List(ctx, tenant)
	if err != nil {
		return nil, err
	}
	for _, t := range tags {
		out[t.ID] = t.Name
	}
	return out, nil
}

// groupFilter construye el filtro de colección. El valor es un UUID
// canónico (solo hexadecimal y guiones), así que no requiere escapado.
func groupFilter(t vo.TenantID) string { return `group_id = "` + t.String() + `"` }

// IndexGroup reindexa por completo la colección y poda los documentos que
// ya no existen. Es síncrono: vuelve cuando Meilisearch ha aplicado los
// cambios.
func (a *MeilisearchAdapter) IndexGroup(ctx context.Context, tenant vo.TenantID) error {
	if tenant.IsZero() {
		return domain.ErrForbidden
	}
	if err := a.setup(ctx); err != nil {
		return err
	}
	rev := time.Now().UnixMicro()
	tagNames, err := a.tagNames(ctx, tenant)
	if err != nil {
		return err
	}
	page := shared.NewPage(1, shared.MaxPageSize)
	for {
		q := dto.EntityQuery{Page: page, IncludeArchived: true, OrderBy: dto.OrderByCreatedAt}
		res, _, err := a.entities.List(ctx, tenant, q, nil)
		if err != nil {
			return err
		}
		if len(res.Items) > 0 {
			ids := make([]vo.ID, len(res.Items))
			for i, e := range res.Items {
				ids[i] = e.ID
			}
			byEntity, err := a.entities.TagIDsByEntity(ctx, tenant, ids)
			if err != nil {
				return err
			}
			docs := make([]Document, len(res.Items))
			for i, e := range res.Items {
				var names []string
				for _, id := range byEntity[e.ID] {
					if n, ok := tagNames[id]; ok {
						names = append(names, n)
					}
				}
				docs[i] = toDocument(e, rev, names)
			}
			var ref taskRef
			if err := a.do(ctx, http.MethodPost, a.indexPath("/documents?primaryKey=id"), docs, &ref); err != nil {
				return err
			}
			if err := a.wait(ctx, ref); err != nil {
				return err
			}
		}
		if page.Number*page.Size >= res.Total || len(res.Items) == 0 {
			break
		}
		page.Number++
	}
	var ref taskRef
	filter := fmt.Sprintf("%s AND rev != %d", groupFilter(tenant), rev)
	if err := a.do(ctx, http.MethodPost, a.indexPath("/documents/delete"), map[string]string{"filter": filter}, &ref); err != nil {
		return err
	}
	if err := a.wait(ctx, ref); err != nil {
		return err
	}
	a.mu.Lock()
	a.indexed[tenant] = true
	a.mu.Unlock()
	return nil
}

// Search devuelve los IDs que coinciden, siempre filtrados por colección.
func (a *MeilisearchAdapter) Search(ctx context.Context, tenant vo.TenantID, text string, limit int) ([]vo.ID, error) {
	if tenant.IsZero() {
		return nil, domain.ErrForbidden
	}
	text = strings.TrimSpace(text)
	if text == "" {
		return []vo.ID{}, nil
	}
	if limit <= 0 || limit > a.opts.MaxHits {
		limit = a.opts.MaxHits
	}
	a.mu.Lock()
	done := a.indexed[tenant]
	a.mu.Unlock()
	if !done {
		if err := a.IndexGroup(ctx, tenant); err != nil {
			return nil, err
		}
	}
	req := map[string]any{
		"q": text, "filter": groupFilter(tenant), "limit": limit, "attributesToRetrieve": []string{"id"},
	}
	var res struct {
		Hits []struct {
			ID string `json:"id"`
		} `json:"hits"`
	}
	if err := a.do(ctx, http.MethodPost, a.indexPath("/search"), req, &res); err != nil {
		return nil, err
	}
	ids := make([]vo.ID, 0, len(res.Hits))
	for _, h := range res.Hits {
		id, err := vo.ParseID(h.ID)
		if err != nil {
			continue
		}
		ids = append(ids, id)
	}
	return ids, nil
}

// --- Debounce -------------------------------------------------------------------

// schedule (re)programa el reindexado de la colección.
func (a *MeilisearchAdapter) schedule(tenant vo.TenantID) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.closed || tenant.IsZero() {
		return
	}
	if t, ok := a.timers[tenant]; ok {
		t.Reset(a.opts.Debounce)
		return
	}
	a.timers[tenant] = time.AfterFunc(a.opts.Debounce, func() { a.fire(tenant) })
}

func (a *MeilisearchAdapter) fire(tenant vo.TenantID) {
	a.mu.Lock()
	if a.closed {
		a.mu.Unlock()
		return
	}
	delete(a.timers, tenant)
	a.wg.Add(1)
	a.mu.Unlock()
	defer a.wg.Done()
	if err := a.IndexGroup(a.ctx, tenant); err != nil {
		a.log.Error().Err(err).Str("tenant", tenant.String()).Msg("meilisearch reindex failed")
		a.mu.Lock()
		delete(a.indexed, tenant) // la próxima búsqueda lo reintenta
		a.mu.Unlock()
	}
}

// Pending indica cuántas colecciones esperan reindexado (tests).
func (a *MeilisearchAdapter) Pending() int {
	a.mu.Lock()
	defer a.mu.Unlock()
	return len(a.timers)
}

// Close anula suscripciones y temporizadores y espera a los reindexados en
// curso.
func (a *MeilisearchAdapter) Close() {
	a.mu.Lock()
	if a.closed {
		a.mu.Unlock()
		return
	}
	a.closed = true
	for _, t := range a.timers {
		t.Stop()
	}
	a.timers = nil
	a.mu.Unlock()
	for _, u := range a.unsub {
		u()
	}
	a.cancel()
	a.wg.Wait()
}

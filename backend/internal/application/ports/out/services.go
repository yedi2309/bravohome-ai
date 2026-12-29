package out

import (
	"context"
	"errors"
	"io"
	"time"

	"github.com/yedi2309/bravohome-ai/backend/internal/application/dto"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain/labeling"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain/transfer"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain/vo"
)

// --- Búsqueda ---------------------------------------------------------------

// SearchEngine resuelve búsquedas de texto libre (SQL nativo o Meilisearch,
// ADR-006). Devuelve los IDs que coinciden, siempre dentro de la colección.
type SearchEngine interface {
	Search(ctx context.Context, tenant vo.TenantID, text string, limit int) ([]vo.ID, error)
	IndexGroup(ctx context.Context, tenant vo.TenantID) error
}

// --- Almacenamiento ---------------------------------------------------------

// BlobStore guarda ficheros binarios (adjuntos, iconos, backups). Las claves
// las construye la aplicación con el prefijo de la colección
// ("<gid>/documents/<hash>") y nunca a partir de rutas del cliente.
type BlobStore interface {
	Put(ctx context.Context, key string, r io.Reader, contentType string) error
	Get(ctx context.Context, key string) (io.ReadCloser, error)
	Exists(ctx context.Context, key string) (bool, error)
	Delete(ctx context.Context, key string) error
	DeletePrefix(ctx context.Context, prefix string) error
}

// ContentHasher calcula el hash de contenido para deduplicar (BLAKE3).
type ContentHasher interface {
	Hash(r io.Reader) (hexDigest string, size int64, err error)
}

// ErrTooLarge indica que un fichero o flujo supera su límite de tamaño
// (HTTP 413).
var ErrTooLarge = errors.New("payload too large")

// SpooledFile es un fichero temporal ya leído: se puede releer desde el
// principio tantas veces como haga falta (hash y almacenamiento).
type SpooledFile interface {
	io.Reader
	io.Seeker
	Size() int64
	// Sniff devuelve el tipo MIME detectado por contenido.
	Sniff() string
	Close() error
}

// Spooler copia un flujo entrante a almacenamiento temporal, con un límite
// de tamaño (ErrTooLarge si se supera).
type Spooler interface {
	Spool(r io.Reader, limit int64) (SpooledFile, error)
}

// ImageProcessor genera miniaturas.
type ImageProcessor interface {
	// Thumbnail decodifica la imagen, corrige la orientación EXIF y la reduce
	// para que quepa en maxW x maxH. Rechaza imágenes de más de
	// media.MaxImageDimension píxeles por lado sin decodificarlas.
	Thumbnail(r io.Reader, mime string, maxW, maxH int) (data []byte, outMime string, err error)
}

// --- Reportes y backups ------------------------------------------------------

// InventoryCSV lee y escribe el CSV de inventario BH.* y la lista de
// materiales. La escritura neutraliza la inyección de fórmulas
// (=, +, -, @, tabulador y retorno de carro al inicio de una celda).
type InventoryCSV interface {
	Read(r io.Reader) ([]dto.InventoryRow, error)
	Write(w io.Writer, rows []dto.InventoryRow) error
	WriteBillOfMaterials(w io.Writer, rows []dto.BOMRow) error
}

// BlobOpener abre un blob por su ruta relativa dentro de la colección.
type BlobOpener func(ctx context.Context, key string) (io.ReadCloser, error)

// BackupArchive empaqueta y desempaqueta backups ZIP de una colección.
type BackupArchive interface {
	// Write escribe manifest.json, las tablas y los blobs de m.Blobs.
	// progress (puede ser nil) recibe los blobs escritos y el total.
	Write(ctx context.Context, w io.Writer, m transfer.Manifest, s transfer.Snapshot, open BlobOpener, progress func(done, total int)) error
	// Open lee un backup aplicando las defensas anti Zip Slip y Zip Bomb y
	// comprueba el manifest. El Backup devuelto debe cerrarse.
	Open(ctx context.Context, r io.Reader) (Backup, error)
}

// Backup es un backup abierto y validado.
type Backup interface {
	Manifest() transfer.Manifest
	Snapshot() transfer.Snapshot
	// OpenBlob abre un blob listado en el manifest.
	OpenBlob(key string) (io.ReadCloser, error)
	Close() error
}

// --- Eventos y trabajos -----------------------------------------------------

// Topic es un tema de eventos.
type Topic string

// Temas publicados en el bus y difundidos por WebSocket a la colección.
const (
	TopicEntityMutation   Topic = "entity.mutation"
	TopicTagMutation      Topic = "tag.mutation"
	TopicLocationMutation Topic = "location.mutation"
	TopicUserMutation     Topic = "user.mutation"
	TopicExportMutation   Topic = "export.mutation"
	TopicImportMutation   Topic = "import.mutation"
	TopicGroupMutation    Topic = "group.mutation"
)

// AllTopics son todos los temas, en el orden en que se documentan.
var AllTopics = []Topic{
	TopicEntityMutation, TopicTagMutation, TopicLocationMutation, TopicUserMutation,
	TopicExportMutation, TopicImportMutation, TopicGroupMutation,
}

// Event es un evento de dominio difundido por colección. UserID se rellena en
// eventos dirigidos a un único usuario (preferencias).
type Event struct {
	Topic  Topic
	Tenant vo.TenantID
	UserID *vo.ID
}

// EventPublisher es el bus de eventos en proceso (canal con buffer de 100).
type EventPublisher interface {
	Publish(e Event)
	// Subscribe registra fn para topic y devuelve la función para anularlo.
	Subscribe(topic Topic, fn func(Event)) (unsubscribe func())
}

// JobQueue encola trabajos para los workers PubSub.
type JobQueue interface {
	Enqueue(ctx context.Context, queue string, payload []byte) error
}

// Colas de trabajos asíncronos.
const (
	QueueThumbnails       = "thumbnails"
	QueueCollectionExport = "collection_export"
	QueueCollectionImport = "collection_import"
)

// --- Notificaciones ---------------------------------------------------------

// Mail es un correo saliente.
type Mail struct {
	To      vo.Email
	Subject string
	Text    string
	HTML    string
}

// Mailer envía correo (SMTP).
type Mailer interface {
	Send(ctx context.Context, m Mail) error
	Enabled() bool
}

// NotificationSender envía un mensaje a una URL Shoutrrr. La implementación
// aplica la guardia SSRF tras resolver DNS.
type NotificationSender interface {
	Send(ctx context.Context, url, message string) error
}

// --- IA e integraciones externas ---------------------------------------------

// ErrNoMatch indica que un proveedor externo no identificó nada (Cloud
// Vision sin coincidencias): HTTP 422.
var ErrNoMatch = errors.New("no match found")

// ErrUpstream indica que un proveedor externo (Gemini, Vision, Iconify,
// fuentes de códigos de barras) falló o devolvió una respuesta inválida:
// HTTP 502 sin detalles del proveedor.
var ErrUpstream = errors.New("upstream service failed")

// AIEnricher propone fichas de producto (Gemini + Cloud Vision).
type AIEnricher interface {
	Enabled() bool
	LookupByText(ctx context.Context, req dto.AILookupCmd) (dto.ProductSuggestion, error)
	LookupByPicture(ctx context.Context, req dto.PictureLookupCmd) (dto.PictureSuggestion, error)
}

// BarcodeLookup busca un producto por EAN/UPC en varias fuentes.
type BarcodeLookup interface {
	Lookup(ctx context.Context, ean string) ([]dto.BarcodeProduct, error)
}

// ImageSearch busca fotos de producto por texto (Wikimedia y, si está
// configurado, SearXNG) y las devuelve ya descargadas con la guardia SSRF.
// Una lista vacía significa "sin resultados"; out.ErrUpstream, que todos
// los proveedores fallaron.
type ImageSearch interface {
	Search(ctx context.Context, cmd dto.ImageSearchCmd) ([]dto.ImageCandidate, error)
}

// IconFetcher descarga y sanea iconos de Iconify.
type IconFetcher interface {
	FetchIconify(ctx context.Context, prefix, name string) (svg []byte, err error)
}

// SVGSanitizer elimina scripts, manejadores on*, foreignObject y URIs
// peligrosas de un SVG.
type SVGSanitizer interface {
	Sanitize(svg []byte) ([]byte, error)
}

// --- Etiquetas --------------------------------------------------------------

// LabelData son los valores de los placeholders de una etiqueta.
type LabelData struct {
	Values map[labeling.Placeholder]string
}

// LabelRenderer convierte una plantilla Fabric.js y sus datos en PNG o PDF.
type LabelRenderer interface {
	// Validate comprueba que el JSON del lienzo es un documento Fabric.js
	// que el renderizador sabe dibujar (tipos, límites y datos embebidos).
	Validate(canvas []byte) error
	Render(ctx context.Context, t labeling.LabelTemplate, data []LabelData, opts RenderOptions) (dto.RenderedLabel, error)
	// QRCode genera un QR JPEG con el logo de BravoHome en el centro.
	QRCode(data string) (dto.RenderedLabel, error)
}

// RenderOptions controla la maquetación del render. PageSize vacío usa la
// hoja de la plantilla o, sin hoja, una página por etiqueta.
type RenderOptions struct {
	Format       labeling.OutputFormat
	PageSize     labeling.PageSize
	ShowCutGuide bool
	SkipLabels   int
}

// LabelPrinter envía un fichero al comando de impresión configurado, sin
// intérprete de shell y con timeout.
type LabelPrinter interface {
	Enabled() bool
	Print(ctx context.Context, file []byte, copies int) error
}

// --- Seguridad ----------------------------------------------------------------

// PasswordHasher implementa Argon2id (m=65536 KiB, t=3, p=2).
type PasswordHasher interface {
	Hash(password string) (string, error)
	// Verify compara en tiempo constante.
	Verify(hash, password string) (bool, error)
	// DummyVerify consume el mismo tiempo que Verify cuando el usuario no
	// existe, para no permitir enumeración de cuentas por tiempo.
	DummyVerify(password string)
}

// TokenService genera secretos opacos y calcula sus hashes.
type TokenService interface {
	// RandomSecret devuelve 256 bits aleatorios codificados en base64url
	// (state, nonce y verificador PKCE de OIDC).
	RandomSecret() (string, error)
	// NewSessionToken devuelve el token en claro y su SHA-256.
	NewSessionToken() (plain string, hash []byte, err error)
	HashSessionToken(plain string) []byte
	// NewAPIKey devuelve "bh_..." en claro y su HMAC-SHA256 con pepper.
	NewAPIKey() (plain string, hash []byte, err error)
	HashAPIKey(plain string) []byte
}

// OIDCClaims son los datos verificados del IdP.
type OIDCClaims struct {
	Issuer        string
	Subject       string
	Email         string
	EmailVerified bool
	Name          string
	Groups        []string
}

// OIDCProvider implementa el flujo OIDC con PKCE S256.
type OIDCProvider interface {
	Enabled() bool
	AuthCodeURL(state, nonce, pkceVerifier string) string
	// Exchange intercambia el código, verifica firma, nonce y, si está
	// configurado, email_verified y allowed_groups.
	Exchange(ctx context.Context, code, pkceVerifier, nonce string) (OIDCClaims, error)
}

// --- Auditoría ----------------------------------------------------------------

// AuditEvent es el nombre de un evento de seguridad.
type AuditEvent string

// Eventos auditados (NIST CSF Detect).
const (
	AuditLoginSuccess     AuditEvent = "auth.login.success"
	AuditLoginFailure     AuditEvent = "auth.login.failure"
	AuditOIDCCallback     AuditEvent = "auth.oidc.callback"
	AuditPasswordReset    AuditEvent = "auth.password.reset"
	AuditAPIKeyCreate     AuditEvent = "apikey.create"
	AuditAPIKeyRevoke     AuditEvent = "apikey.revoke"
	AuditTenantDenied     AuditEvent = "tenant.access.denied"
	AuditMemberRemoved    AuditEvent = "group.member.removed"
	AuditGroupDeleted     AuditEvent = "group.deleted"
	AuditInventoryWiped   AuditEvent = "inventory.wiped"
	AuditExportCreated    AuditEvent = "export.created"
	AuditExportDownloaded AuditEvent = "export.downloaded"
	AuditImportStarted    AuditEvent = "import.started"
	AuditImportFailed     AuditEvent = "import.failed"
	AuditSSRFBlocked      AuditEvent = "ssrf.blocked"
)

// Outcome es el resultado de una acción auditada.
type Outcome string

const (
	OutcomeSuccess Outcome = "success"
	OutcomeFailure Outcome = "failure"
	OutcomeDenied  Outcome = "denied"
)

// AuditRecord es un registro de auditoría. No debe contener secretos, tokens,
// contraseñas, URLs con credenciales ni PII más allá de IDs opacos.
type AuditRecord struct {
	Event   AuditEvent
	Actor   *vo.ID
	Tenant  *vo.TenantID
	Outcome Outcome
	// Detail admite solo valores no sensibles (motivo, recurso, IP).
	Detail map[string]string
	At     time.Time
}

// SecurityAuditLogger registra eventos de seguridad estructurados.
type SecurityAuditLogger interface {
	Record(ctx context.Context, r AuditRecord)
}

// SecretBox cifra y descifra secretos guardados en la base de datos con una
// clave que solo conoce el servidor (AEAD). Open falla si el blob se alteró
// o se cifró con otra clave.
type SecretBox interface {
	Seal(plain []byte) ([]byte, error)
	Open(sealed []byte) ([]byte, error)
}

// AIEnricherFactory crea el proveedor de IA de un usuario a partir de su
// configuración. Devuelve nil si el proveedor no existe o no tiene clave.
type AIEnricherFactory interface {
	For(cfg dto.AIProviderConfig) AIEnricher
}

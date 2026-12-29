package usecases

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"io"
	"regexp"
	"strings"

	"github.com/yedi2309/bravohome-ai/backend/internal/application/dto"
	"github.com/yedi2309/bravohome-ai/backend/internal/application/ports/in"
	"github.com/yedi2309/bravohome-ai/backend/internal/application/ports/out"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain/labeling"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain/media"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain/transfer"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain/vo"
)

// ProductDeps son los puertos de IA, códigos de barras, búsqueda de fotos e
// iconos. AI, Barcodes e Images pueden ser nil: sus endpoints responden
// entonces 503. AIKeys y AIFactory (ADR-021) dan a cada usuario su propio
// proveedor; sin ellos, o si el usuario no eligió uno, se usa AI.
type ProductDeps struct {
	AI        out.AIEnricher
	AIKeys    AIKeyResolver
	AIFactory out.AIEnricherFactory
	Barcodes  out.BarcodeLookup
	Images    out.ImageSearch
	Icons     out.IconFetcher
	SVG       out.SVGSanitizer
	Blobs     out.BlobStore
	Spooler   out.Spooler
}

// ProductUseCase implementa in.ProductUseCase (UC10, UC11).
type ProductUseCase struct {
	p ProductDeps
}

var _ in.ProductUseCase = (*ProductUseCase)(nil)

// NewProductUseCase crea el caso de uso.
func NewProductUseCase(p ProductDeps) (*ProductUseCase, error) {
	if p.Icons == nil || p.SVG == nil || p.Blobs == nil || p.Spooler == nil {
		return nil, errIncomplete
	}
	return &ProductUseCase{p: p}, nil
}

// enricher elige la IA de la petición: la del usuario si configuró una
// (ADR-021) y, si no, la del servidor. Sin ninguna, 503.
func (uc *ProductUseCase) enricher(ctx context.Context, actor dto.Actor) (out.AIEnricher, error) {
	if uc.p.AIKeys != nil && uc.p.AIFactory != nil {
		cfg, ok, err := uc.p.AIKeys.ResolveAI(ctx, actor.UserID)
		if err != nil {
			return nil, err
		}
		if ok {
			if e := uc.p.AIFactory.For(cfg); e != nil && e.Enabled() {
				return e, nil
			}
		}
	}
	if uc.p.AI == nil || !uc.p.AI.Enabled() {
		return nil, ErrFeatureUnavailable
	}
	return uc.p.AI, nil
}

// AILookup propone una ficha a partir de texto. La ficha nunca se guarda
// aquí: el formulario la muestra y la persona decide (OWASP LLM01).
func (uc *ProductUseCase) AILookup(ctx context.Context, actor dto.Actor, cmd dto.AILookupCmd) (dto.ProductSuggestion, error) {
	if err := memberOf(actor); err != nil {
		return dto.ProductSuggestion{}, err
	}
	ai, err := uc.enricher(ctx, actor)
	if err != nil {
		return dto.ProductSuggestion{}, err
	}
	if err := cmd.Validate(); err != nil {
		return dto.ProductSuggestion{}, err
	}
	cmd.Prompt = strings.TrimSpace(cmd.Prompt)
	return ai.LookupByText(ctx, cmd)
}

// PictureLookup identifica un producto por foto. El tipo de la imagen se
// decide por su contenido, no por el declarado.
func (uc *ProductUseCase) PictureLookup(ctx context.Context, actor dto.Actor, cmd dto.PictureLookupCmd) (dto.PictureSuggestion, error) {
	if err := memberOf(actor); err != nil {
		return dto.PictureSuggestion{}, err
	}
	ai, err := uc.enricher(ctx, actor)
	if err != nil {
		return dto.PictureSuggestion{}, err
	}
	if len(cmd.Image) > 0 {
		mime, err := uc.sniff(cmd.Image, media.MaxAIImageBytes)
		if err != nil {
			return dto.PictureSuggestion{}, err
		}
		cmd.MimeType = mime
	}
	if err := cmd.Validate(); err != nil {
		return dto.PictureSuggestion{}, err
	}
	return ai.LookupByPicture(ctx, cmd)
}

// BarcodeLookup busca un EAN/UPC con dígito de control válido.
func (uc *ProductUseCase) BarcodeLookup(ctx context.Context, actor dto.Actor, ean string) ([]dto.BarcodeProduct, error) {
	if err := memberOf(actor); err != nil {
		return nil, err
	}
	code, err := labeling.ParseProductCode(ean)
	if err != nil {
		return nil, err
	}
	if uc.p.Barcodes == nil {
		return nil, ErrFeatureUnavailable
	}
	return uc.p.Barcodes.Lookup(ctx, code)
}

// SearchImages busca fotos del producto por su descripción. Solo propone:
// la persona elige una y se sube como cualquier otra foto.
func (uc *ProductUseCase) SearchImages(ctx context.Context, actor dto.Actor, cmd dto.ImageSearchCmd) ([]dto.ImageCandidate, error) {
	if err := memberOf(actor); err != nil {
		return nil, err
	}
	if uc.p.Images == nil {
		return nil, ErrFeatureUnavailable
	}
	if err := cmd.Validate(); err != nil {
		return nil, err
	}
	cmd.Query = strings.Join(strings.Fields(cmd.Query), " ")
	return uc.p.Images.Search(ctx, cmd)
}

// sniff detecta el tipo MIME por contenido.
func (uc *ProductUseCase) sniff(data []byte, limit int64) (string, error) {
	f, err := uc.p.Spooler.Spool(bytes.NewReader(data), limit)
	if err != nil {
		return "", err
	}
	defer func() { _ = f.Close() }()
	return f.Sniff(), nil
}

// dataURLRe valida "data:<tipo>[;parámetros];base64,<datos>".
var dataURLRe = regexp.MustCompile(`^data:([a-z]+/[a-z0-9.+-]+)((?:;[a-z0-9-]+=[a-z0-9-]+)*);base64,`)

// DecodeDataURL decodifica un data URL base64 de como mucho limit bytes y
// devuelve el tipo declarado (que no se usa para decidir nada) y los datos.
func DecodeDataURL(s string, limit int) (declared string, data []byte, err error) {
	s = strings.TrimSpace(s)
	m := dataURLRe.FindStringSubmatch(strings.ToLower(s[:min(len(s), 256)]))
	if m == nil {
		return "", nil, domain.NewValidation("data", "must be a base64 data URL")
	}
	payload := s[len(m[0]):]
	if base64.StdEncoding.DecodedLen(len(payload)) > limit+3 {
		return "", nil, out.ErrTooLarge
	}
	data, err = base64.StdEncoding.DecodeString(payload)
	if err != nil {
		return "", nil, domain.NewValidation("data", "is not valid base64")
	}
	if len(data) > limit {
		return "", nil, out.ErrTooLarge
	}
	return m[1], data, nil
}

// CreateLocationIcon guarda un icono de Iconify o subido, direccionado por
// el SHA-256 de su contenido ya saneado, en <gid>/icons/<sha256>.<ext>.
func (uc *ProductUseCase) CreateLocationIcon(ctx context.Context, actor dto.Actor, cmd dto.LocationIconCmd) (vo.IconRef, error) {
	if err := memberOf(actor); err != nil {
		return "", err
	}
	if err := cmd.Validate(); err != nil {
		return "", err
	}
	var (
		content []byte
		ext     string
	)
	if cmd.Iconify != "" {
		prefix, name, _ := vo.IconRef(strings.TrimSpace(cmd.Iconify)).Iconify()
		raw, err := uc.p.Icons.FetchIconify(ctx, prefix, name)
		if err != nil {
			return "", err
		}
		if content, err = uc.p.SVG.Sanitize(raw); err != nil {
			return "", domain.NewValidation("iconify", "icon is not a valid SVG")
		}
		ext = "svg"
	} else {
		declared, data, err := DecodeDataURL(cmd.Data, media.MaxIconUploadBytes)
		if err != nil {
			return "", err
		}
		sniffed, err := uc.sniff(data, media.MaxIconUploadBytes)
		if err != nil {
			return "", err
		}
		if e, ok := media.IconExtension(sniffed); ok && e != "svg" {
			content, ext = data, e
		} else if declared == "image/svg+xml" || strings.HasPrefix(sniffed, "text/") {
			// Un SVG se detecta como texto/XML: solo se acepta si el
			// sanitizador lo reconoce como SVG y lo limpia.
			if content, err = uc.p.SVG.Sanitize(data); err != nil {
				return "", domain.NewValidation("data", "must be an SVG, PNG, JPEG, WebP or GIF image")
			}
			ext = "svg"
		} else {
			return "", domain.NewValidation("data", "must be an SVG, PNG, JPEG, WebP or GIF image")
		}
	}
	sum := sha256.Sum256(content)
	file := hex.EncodeToString(sum[:]) + "." + ext
	key := transfer.IconKey(actor.Tenant, file)
	exists, err := uc.p.Blobs.Exists(ctx, key)
	if err != nil {
		return "", err
	}
	if !exists {
		if err := uc.p.Blobs.Put(ctx, key, bytes.NewReader(content), iconMime[ext]); err != nil {
			return "", err
		}
	}
	return vo.IconRef(vo.CustomIconPrefix + file), nil
}

// iconMime son los tipos con los que se sirven los iconos.
var iconMime = map[string]string{
	"svg": "image/svg+xml", "png": "image/png", "jpg": "image/jpeg", "webp": "image/webp", "gif": "image/gif",
}

// IconMime devuelve el tipo de un fichero de icono válido.
func IconMime(file string) string {
	_, ext, _ := strings.Cut(file, ".")
	return iconMime[ext]
}

// OpenLocationIcon abre un icono de la colección (admite tokens de rol
// attachments, para <img src>).
func (uc *ProductUseCase) OpenLocationIcon(ctx context.Context, actor dto.Actor, file string) (string, io.ReadCloser, error) {
	if err := actor.Validate(); err != nil {
		return "", nil, err
	}
	if !vo.ValidCustomIconFile(file) {
		return "", nil, domain.ErrNotFound
	}
	r, err := uc.p.Blobs.Get(ctx, transfer.IconKey(actor.Tenant, file))
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return "", nil, domain.ErrNotFound
		}
		return "", nil, err
	}
	return IconMime(file), r, nil
}

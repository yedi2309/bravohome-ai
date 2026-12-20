package v1

import (
	"encoding/base64"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/yedi2309/bravohome-ai/backend/internal/adapters/inbound/http/web"
	"github.com/yedi2309/bravohome-ai/backend/internal/application/dto"
	"github.com/yedi2309/bravohome-ai/backend/internal/application/ports/out"
	"github.com/yedi2309/bravohome-ai/backend/internal/application/usecases"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain/media"
)

// AILookupRequest es el cuerpo de POST /products/ai-lookup.
type AILookupRequest struct {
	Prompt       string   `json:"prompt" validate:"required,max=8000"`
	Currency     string   `json:"currency" validate:"omitempty,len=3,alpha"`
	ExistingTags []string `json:"existingTags" validate:"max=500"`
	Language     string   `json:"language" validate:"max=35"`
}

// PictureLookupRequest es el cuerpo de POST /products/picture-lookup.
// image es un data URL o base64 de hasta 8 MB.
type PictureLookupRequest struct {
	Image        string   `json:"image" validate:"required"`
	Currency     string   `json:"currency" validate:"omitempty,len=3,alpha"`
	ExistingTags []string `json:"existingTags" validate:"max=500"`
	Language     string   `json:"language" validate:"max=35"`
}

// VisionResponse resume lo que identificó Cloud Vision.
type VisionResponse struct {
	BestGuess string   `json:"bestGuess"`
	Entities  []string `json:"entities"`
	Pages     []string `json:"pages"`
}

// ProductSuggestionResponse es la ficha propuesta. Nada se guarda hasta que
// la persona la revisa y crea la entidad.
type ProductSuggestionResponse struct {
	Name          string          `json:"name"`
	Description   string          `json:"description"`
	Manufacturer  string          `json:"manufacturer"`
	ModelNumber   string          `json:"modelNumber"`
	Tags          []string        `json:"tags"`
	PurchasePrice *float64        `json:"purchasePrice"`
	Currency      string          `json:"currency,omitempty"`
	PurchaseFrom  string          `json:"purchaseFrom"`
	PurchaseURL   string          `json:"purchaseUrl,omitempty"`
	ImageBase64   string          `json:"imageBase64,omitempty"`
	ImageSource   string          `json:"imageSource,omitempty"`
	Sources       []string        `json:"sources"`
	Vision        *VisionResponse `json:"vision,omitempty"`
	Warning       string          `json:"warning,omitempty"`
}

// BarcodeProductResponse es un producto encontrado por EAN/UPC.
type BarcodeProductResponse struct {
	Name         string `json:"name"`
	Description  string `json:"description"`
	Manufacturer string `json:"manufacturer"`
	ModelNumber  string `json:"modelNumber"`
	ImageBase64  string `json:"imageBase64,omitempty"`
	SearchEngine string `json:"searchEngine"`
	Barcode      string `json:"barcode"`
}

// ImageSearchRequest es el cuerpo de POST /products/image-search.
type ImageSearchRequest struct {
	Query    string `json:"query" validate:"required,max=200"`
	Language string `json:"language" validate:"max=35"`
}

// ImageCandidateResponse es una foto encontrada, ya descargada.
type ImageCandidateResponse struct {
	ImageBase64 string `json:"imageBase64"`
	Title       string `json:"title"`
	Source      string `json:"source"`
	Provider    string `json:"provider"`
	License     string `json:"license,omitempty"`
}

// LocationIconRequest es el cuerpo de POST /location-icons.
type LocationIconRequest struct {
	Iconify string `json:"iconify" validate:"max=128"`
	Data    string `json:"data"`
}

// LocationIconResponse devuelve la referencia "custom:<sha256>.<ext>".
type LocationIconResponse struct {
	Icon string `json:"icon"`
}

func suggestionResponse(p dto.ProductSuggestion) ProductSuggestionResponse {
	res := ProductSuggestionResponse{
		Name: p.Name, Description: p.Description, Manufacturer: p.Manufacturer, ModelNumber: p.ModelNumber,
		Tags: p.Tags, Sources: p.Sources,
	}
	if res.Tags == nil {
		res.Tags = []string{}
	}
	if res.Sources == nil {
		res.Sources = []string{}
	}
	if pr := p.Price; pr != nil {
		amount := pr.Amount
		res.PurchasePrice, res.Currency, res.PurchaseFrom, res.PurchaseURL = &amount, pr.Currency, pr.Store, pr.URL
	}
	if p.Image != nil {
		res.ImageBase64, res.ImageSource = p.Image.DataURL, p.Image.Source
	}
	return res
}

// HandleAILookup godoc
//
//	@Summary		Proponer una ficha con IA a partir de texto
//	@Description	Gemini + Google Search. 503 sin BRAVOHOME_AI_GEMINI_API_KEY; 502 si el proveedor falla. Límite de tasa por usuario.
//	@Tags			Products
//	@Accept			json
//	@Produce		json
//	@Param			payload	body		AILookupRequest	true	"Descripción"
//	@Success		200		{object}	ProductSuggestionResponse
//	@Failure		429		{object}	web.ErrorBody
//	@Failure		503		{object}	web.ErrorBody
//	@Security		Bearer
//	@Router			/v1/products/ai-lookup [post]
func (c *Controller) HandleAILookup(w http.ResponseWriter, r *http.Request) error {
	a, err := actor(r)
	if err != nil {
		return err
	}
	var req AILookupRequest
	if err := web.Decode(r, &req); err != nil {
		return err
	}
	extendDeadlines(w, 4*time.Minute)
	p, err := c.Products.AILookup(r.Context(), a, dto.AILookupCmd{
		Prompt: req.Prompt, Currency: req.Currency, ExistingTags: req.ExistingTags, Language: req.Language,
	})
	if err != nil {
		return err
	}
	web.JSON(w, http.StatusOK, suggestionResponse(p))
	return nil
}

// decodeImage acepta un data URL o base64 sin cabecera.
func decodeImage(s string) ([]byte, error) {
	if strings.HasPrefix(strings.TrimSpace(s), "data:") {
		_, data, err := usecases.DecodeDataURL(s, media.MaxAIImageBytes)
		return data, err
	}
	s = strings.TrimSpace(s)
	if base64.StdEncoding.DecodedLen(len(s)) > media.MaxAIImageBytes+3 {
		return nil, out.ErrTooLarge
	}
	data, err := base64.StdEncoding.DecodeString(s)
	if err != nil {
		return nil, domain.NewValidation("image", "must be a data URL or base64")
	}
	return data, nil
}

// HandlePictureLookup godoc
//
//	@Summary		Identificar un producto por foto
//	@Description	Cloud Vision (WEB_DETECTION) + Gemini. 422 si Vision no identifica nada; warning si Gemini falla.
//	@Tags			Products
//	@Accept			json
//	@Produce		json
//	@Param			payload	body		PictureLookupRequest	true	"Foto"
//	@Success		200		{object}	ProductSuggestionResponse
//	@Failure		422		{object}	web.ErrorBody
//	@Failure		503		{object}	web.ErrorBody
//	@Security		Bearer
//	@Router			/v1/products/picture-lookup [post]
func (c *Controller) HandlePictureLookup(w http.ResponseWriter, r *http.Request) error {
	a, err := actor(r)
	if err != nil {
		return err
	}
	var req PictureLookupRequest
	if err := web.Decode(r, &req); err != nil {
		return err
	}
	img, err := decodeImage(req.Image)
	if err != nil {
		return err
	}
	extendDeadlines(w, 4*time.Minute)
	p, err := c.Products.PictureLookup(r.Context(), a, dto.PictureLookupCmd{
		Image: img, Currency: req.Currency, ExistingTags: req.ExistingTags, Language: req.Language,
	})
	if err != nil {
		return err
	}
	res := suggestionResponse(p.ProductSuggestion)
	res.Vision = &VisionResponse{BestGuess: p.Vision.BestGuess, Entities: p.Vision.Entities, Pages: p.Vision.Pages}
	if res.Vision.Entities == nil {
		res.Vision.Entities = []string{}
	}
	if res.Vision.Pages == nil {
		res.Vision.Pages = []string{}
	}
	res.Warning = p.Warning
	web.JSON(w, http.StatusOK, res)
	return nil
}

// HandleBarcodeSearch godoc
//
//	@Summary	Buscar un producto por EAN/UPC
//	@Tags		Products
//	@Produce	json
//	@Param		productEAN	query		string	true	"GTIN-8, UPC-A, EAN-13 o GTIN-14"
//	@Success	200			{array}		BarcodeProductResponse
//	@Failure	400			{object}	web.ErrorBody
//	@Security	Bearer
//	@Router		/v1/products/search-from-barcode [get]
func (c *Controller) HandleBarcodeSearch(w http.ResponseWriter, r *http.Request) error {
	a, err := actor(r)
	if err != nil {
		return err
	}
	ps, err := c.Products.BarcodeLookup(r.Context(), a, r.URL.Query().Get("productEAN"))
	if err != nil {
		return err
	}
	res := make([]BarcodeProductResponse, len(ps))
	for i, p := range ps {
		res[i] = BarcodeProductResponse{
			Name: p.Name, Description: p.Description, Manufacturer: p.Manufacturer, ModelNumber: p.ModelNumber,
			ImageBase64: p.ImageBase64, SearchEngine: p.SearchEngine, Barcode: p.Barcode,
		}
	}
	web.JSON(w, http.StatusOK, res)
	return nil
}

// HandleImageSearch godoc
//
//	@Summary		Buscar fotos de un producto por su descripción
//	@Description	Wikipedia y Wikimedia Commons (sin clave) y, si está configurado, SearXNG. Devuelve hasta 8 fotos ya descargadas; nada se adjunta sin que la persona elija. 503 si no hay proveedores; 502 si todos fallan. Límite de tasa por usuario.
//	@Tags			Products
//	@Accept			json
//	@Produce		json
//	@Param			payload	body		ImageSearchRequest	true	"Descripción"
//	@Success		200		{array}		ImageCandidateResponse
//	@Failure		400		{object}	web.ErrorBody
//	@Failure		429		{object}	web.ErrorBody
//	@Failure		502		{object}	web.ErrorBody
//	@Failure		503		{object}	web.ErrorBody
//	@Security		Bearer
//	@Router			/v1/products/image-search [post]
func (c *Controller) HandleImageSearch(w http.ResponseWriter, r *http.Request) error {
	a, err := actor(r)
	if err != nil {
		return err
	}
	var req ImageSearchRequest
	if err := web.Decode(r, &req); err != nil {
		return err
	}
	cs, err := c.Products.SearchImages(r.Context(), a, dto.ImageSearchCmd{Query: req.Query, Language: req.Language})
	if err != nil {
		return err
	}
	res := make([]ImageCandidateResponse, len(cs))
	for i, x := range cs {
		res[i] = ImageCandidateResponse{
			ImageBase64: x.ImageBase64, Title: x.Title, Source: x.Source, Provider: x.Provider, License: x.License,
		}
	}
	web.JSON(w, http.StatusOK, res)
	return nil
}

// HandleLocationIconCreate godoc
//
//	@Summary		Crear un icono de ubicación
//	@Description	Desde Iconify ("prefix:name", SVG de hasta 256 KiB) o subido como data URL (SVG, PNG, JPEG, WebP o GIF de hasta 1 MiB). Los SVG se sanean.
//	@Tags			Locations
//	@Accept			json
//	@Produce		json
//	@Param			payload	body		LocationIconRequest	true	"Origen"
//	@Success		201		{object}	LocationIconResponse
//	@Failure		400		{object}	web.ErrorBody
//	@Security		Bearer
//	@Router			/v1/location-icons [post]
func (c *Controller) HandleLocationIconCreate(w http.ResponseWriter, r *http.Request) error {
	a, err := actor(r)
	if err != nil {
		return err
	}
	var req LocationIconRequest
	if err := web.Decode(r, &req); err != nil {
		return err
	}
	ref, err := c.Products.CreateLocationIcon(r.Context(), a, dto.LocationIconCmd{Iconify: req.Iconify, Data: req.Data})
	if err != nil {
		return err
	}
	web.JSON(w, http.StatusCreated, LocationIconResponse{Icon: ref.String()})
	return nil
}

// HandleLocationIconGet godoc
//
//	@Summary		Descargar un icono de ubicación
//	@Description	Admite el token de adjuntos. Inmutable (direccionado por hash) y con CSP sandbox.
//	@Tags			Locations
//	@Produce		image/svg+xml,png,jpeg,image/webp,gif
//	@Param			file	path	string	true	"<sha256>.<ext>"
//	@Success		200
//	@Failure		404	{object}	web.ErrorBody
//	@Security		Bearer
//	@Router			/v1/location-icons/{file} [get]
func (c *Controller) HandleLocationIconGet(w http.ResponseWriter, r *http.Request) error {
	a, err := actor(r)
	if err != nil {
		return err
	}
	mimeType, rc, err := c.Products.OpenLocationIcon(r.Context(), a, chi.URLParam(r, "file"))
	if err != nil {
		return err
	}
	defer func() { _ = rc.Close() }()
	h := w.Header()
	h.Set("Content-Type", mimeType)
	h.Set("Cache-Control", "private, max-age=31536000, immutable")
	h.Set("Content-Security-Policy", "sandbox; default-src 'none'; style-src 'unsafe-inline'")
	h.Set("Content-Disposition", "inline")
	w.WriteHeader(http.StatusOK)
	_, _ = io.Copy(w, io.LimitReader(rc, media.MaxIconUploadBytes))
	return nil
}

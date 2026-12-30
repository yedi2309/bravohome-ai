// Package iconify implementa out.IconFetcher: descarga un icono de
// api.iconify.design con la guardia SSRF y un límite de 256 KiB, y lo
// convierte en un documento SVG. El SVG se sanea después en el caso de uso
// con out.SVGSanitizer.
//
// Se usa la API JSON ({prefix}.json?icons=name) y no {prefix}/{name}.svg:
// Cloudflare limita por IP el endpoint SVG (HTTP 429, "error code: 1015")
// y el selector de iconos lo agota con sus vistas previas.
package iconify

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"

	"github.com/yedi2309/bravohome-ai/backend/internal/adapters/outbound/webfetch"
	"github.com/yedi2309/bravohome-ai/backend/internal/application/ports/out"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain/media"
)

// DefaultBaseURL es la API pública de Iconify.
const DefaultBaseURL = "https://api.iconify.design"

// maxAliasDepth acota la cadena de alias que se sigue.
const maxAliasDepth = 8

// nameRe coincide con prefijos y nombres de Iconify (vo.IconRef).
var nameRe = regexp.MustCompile(`^[a-z0-9]+(?:[-_][a-z0-9]+)*$`)

// Fetcher implementa out.IconFetcher.
type Fetcher struct {
	Web     *webfetch.Fetcher
	BaseURL string
}

var _ out.IconFetcher = (*Fetcher)(nil)

// iconProps son las propiedades de un icono o alias del formato IconifyJSON.
type iconProps struct {
	Body   *string  `json:"body"`
	Parent string   `json:"parent"`
	Left   *float64 `json:"left"`
	Top    *float64 `json:"top"`
	Width  *float64 `json:"width"`
	Height *float64 `json:"height"`
	Rotate int      `json:"rotate"`
	HFlip  bool     `json:"hFlip"`
	VFlip  bool     `json:"vFlip"`
}

type iconSet struct {
	Left    *float64             `json:"left"`
	Top     *float64             `json:"top"`
	Width   *float64             `json:"width"`
	Height  *float64             `json:"height"`
	Icons   map[string]iconProps `json:"icons"`
	Aliases map[string]iconProps `json:"aliases"`
}

// FetchIconify descarga {base}/{prefix}.json?icons={name} y devuelve el SVG.
// Un icono inexistente es un error de validación; cualquier otro fallo,
// out.ErrUpstream.
func (f *Fetcher) FetchIconify(ctx context.Context, prefix, name string) ([]byte, error) {
	if !nameRe.MatchString(prefix) || !nameRe.MatchString(name) {
		return nil, domain.NewValidation("iconify", "must be prefix:name")
	}
	base := f.BaseURL
	if base == "" {
		base = DefaultBaseURL
	}
	u := strings.TrimRight(base, "/") + "/" + url.PathEscape(prefix) + ".json?icons=" + url.QueryEscape(name)
	body, _, err := f.Web.Get(ctx, u, media.MaxIconifySVGBytes, "application/json")
	if err != nil {
		var se *webfetch.StatusError
		switch {
		case errors.As(err, &se) && se.Code == http.StatusNotFound:
			return nil, domain.NewValidation("iconify", "icon does not exist")
		case errors.Is(err, out.ErrTooLarge):
			return nil, domain.NewValidation("iconify", "icon exceeds 256 KiB")
		case ctx.Err() != nil:
			return nil, ctx.Err()
		}
		return nil, fmt.Errorf("%w: iconify", out.ErrUpstream)
	}
	// Iconify responde 200 con el texto "404" para colecciones desconocidas.
	if bytes.Equal(bytes.TrimSpace(body), []byte("404")) {
		return nil, domain.NewValidation("iconify", "icon does not exist")
	}
	var set iconSet
	if err := json.Unmarshal(body, &set); err != nil {
		return nil, fmt.Errorf("%w: iconify", out.ErrUpstream)
	}
	svg, ok := set.svg(name)
	if !ok {
		return nil, domain.NewValidation("iconify", "icon does not exist")
	}
	return []byte(svg), nil
}

// resolve sigue los alias hasta el icono y combina sus propiedades como
// mergeIconData de @iconify/utils: el hijo sustituye la caja, los giros se
// suman y los volteos se alternan.
func (s *iconSet) resolve(name string) (iconProps, bool) {
	var chain []iconProps
	for range maxAliasDepth {
		if ic, ok := s.Icons[name]; ok && ic.Body != nil {
			res := ic
			for i := len(chain) - 1; i >= 0; i-- {
				a := chain[i]
				for _, p := range []struct{ dst, src **float64 }{{&res.Left, &a.Left}, {&res.Top, &a.Top}, {&res.Width, &a.Width}, {&res.Height, &a.Height}} {
					if *p.src != nil {
						*p.dst = *p.src
					}
				}
				res.Rotate = (res.Rotate + a.Rotate) % 4
				res.HFlip = res.HFlip != a.HFlip
				res.VFlip = res.VFlip != a.VFlip
			}
			return res, true
		}
		a, ok := s.Aliases[name]
		if !ok || a.Parent == "" {
			return iconProps{}, false
		}
		chain = append(chain, a)
		name = a.Parent
	}
	return iconProps{}, false
}

// svg construye el documento como iconToSVG de @iconify/utils.
func (s *iconSet) svg(name string) (string, bool) {
	ic, ok := s.resolve(name)
	if !ok {
		return "", false
	}
	pick := func(v, def *float64, fallback float64) float64 {
		if v != nil {
			return *v
		}
		if def != nil {
			return *def
		}
		return fallback
	}
	left, top := pick(ic.Left, s.Left, 0), pick(ic.Top, s.Top, 0)
	width, height := pick(ic.Width, s.Width, 16), pick(ic.Height, s.Height, 16)
	if width <= 0 || height <= 0 {
		return "", false
	}

	var tr []string
	rotate := ((ic.Rotate % 4) + 4) % 4
	switch {
	case ic.HFlip && ic.VFlip:
		rotate = (rotate + 2) % 4
	case ic.HFlip:
		tr = append(tr, "translate("+num(width+left)+" "+num(-top)+")", "scale(-1 1)")
		left, top = 0, 0
	case ic.VFlip:
		tr = append(tr, "translate("+num(-left)+" "+num(height+top)+")", "scale(1 -1)")
		left, top = 0, 0
	}
	switch rotate {
	case 1:
		c := num(height/2 + top)
		tr = append([]string{"rotate(90 " + c + " " + c + ")"}, tr...)
	case 2:
		tr = append([]string{"rotate(180 " + num(width/2+left) + " " + num(height/2+top) + ")"}, tr...)
	case 3:
		c := num(width/2 + left)
		tr = append([]string{"rotate(-90 " + c + " " + c + ")"}, tr...)
	}
	if rotate%2 == 1 {
		left, top = top, left
		width, height = height, width
	}
	body := *ic.Body
	if len(tr) > 0 {
		body = `<g transform="` + strings.Join(tr, " ") + `">` + body + `</g>`
	}
	return `<svg xmlns="http://www.w3.org/2000/svg" width="1em" height="1em" viewBox="` +
		num(left) + " " + num(top) + " " + num(width) + " " + num(height) + `">` + body + `</svg>`, true
}

func num(v float64) string {
	if v == 0 {
		v = 0 // sin "-0"
	}
	return strconv.FormatFloat(v, 'f', -1, 64)
}

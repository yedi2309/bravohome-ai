// Package static sirve la SPA Nuxt embebida en el binario (`//go:embed`,
// sección 5.1): los ficheros de `frontend/.output/public` se copian a
// public/ antes de compilar (`task build`) y quedan dentro del ejecutable.
//
// Reglas:
//   - Los ficheros con hash de `/_nuxt/` se cachean un año (immutable); el
//     resto (index.html, sw.js, manifest) se revalida siempre.
//   - Cualquier ruta sin extensión que no sea un fichero devuelve index.html
//     (enrutado del cliente). Una ruta con extensión inexistente es 404: un
//     script que falta nunca se responde con HTML.
//   - Redirecciones de compatibilidad de la sección 5.2: /items -> /search
//     (308), /label/:id -> /tag/:id (308) y /a/:id -> /assets/:id (301).
//   - El HTML lleva una CSP estricta: los scripts en línea de Nuxt se
//     autorizan por su hash SHA-256, calculado al arrancar.
package static

import (
	"bytes"
	"crypto/sha256"
	"embed"
	"encoding/base64"
	"io/fs"
	"net/http"
	"path"
	"regexp"
	"sort"
	"strings"
	"time"
)

//go:embed all:public
var embedded embed.FS

// Handler sirve la SPA desde fsys (raíz = carpeta public de Nuxt).
type Handler struct {
	files http.Handler
	fsys  fs.FS
	index []byte
	csp   string
	mod   time.Time
}

// New devuelve el handler de la SPA embebida, o nil si el binario se compiló
// sin la interfaz (public/ solo contiene .gitkeep): el router responde
// entonces 404 JSON fuera de /api.
func New() http.Handler {
	sub, err := fs.Sub(embedded, "public")
	if err != nil {
		return nil
	}
	h := NewFS(sub)
	if h == nil {
		return nil
	}
	return h
}

// NewFS crea el handler sobre un sistema de ficheros. Devuelve nil si no hay
// index.html.
func NewFS(fsys fs.FS) *Handler {
	index, err := fs.ReadFile(fsys, "index.html")
	if err != nil {
		// nuxt generate deja también 200.html como respaldo de SPA.
		if index, err = fs.ReadFile(fsys, "200.html"); err != nil {
			return nil
		}
	}
	return &Handler{
		files: http.FileServerFS(fsys),
		fsys:  fsys,
		index: index,
		csp:   BuildCSP(index),
		mod:   time.Now(),
	}
}

var (
	labelRe = regexp.MustCompile(`^/label/([^/]+)/?$`)
	assetRe = regexp.MustCompile(`^/a/([^/]+)/?$`)
)

// ServeHTTP implementa http.Handler.
func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.Header().Set("Allow", "GET, HEAD")
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	p := path.Clean("/" + r.URL.Path)
	if target, code, ok := redirect(p); ok {
		if r.URL.RawQuery != "" {
			target += "?" + r.URL.RawQuery
		}
		// nosemgrep: go.lang.security.injection.open-redirect.open-redirect -- target es una ruta relativa fija más un segmento sin '/' (redirect).
		http.Redirect(w, r, target, code) //nolint:gosec // G710: target es siempre una ruta relativa fija más un segmento sin '/' (redirect).
		return
	}
	name := strings.TrimPrefix(p, "/")
	if name != "" && name != "index.html" && name != "200.html" {
		if st, err := fs.Stat(h.fsys, name); err == nil && !st.IsDir() {
			if strings.HasSuffix(name, ".map") {
				http.NotFound(w, r)
				return
			}
			hd := w.Header()
			if strings.HasPrefix(name, "_nuxt/") {
				hd.Set("Cache-Control", "public, max-age=31536000, immutable")
			} else {
				hd.Set("Cache-Control", "no-cache")
			}
			if name == "sw.js" {
				// El service worker controla todo el origen.
				hd.Set("Service-Worker-Allowed", "/")
			}
			r2 := r.Clone(r.Context())
			r2.URL.Path = p
			h.files.ServeHTTP(w, r2)
			return
		}
		if path.Ext(name) != "" {
			http.NotFound(w, r)
			return
		}
	}
	hd := w.Header()
	hd.Set("Content-Type", "text/html; charset=utf-8")
	hd.Set("Cache-Control", "no-cache")
	hd.Set("Content-Security-Policy", h.csp)
	http.ServeContent(w, r, "index.html", h.mod, bytes.NewReader(h.index))
}

// redirect aplica las redirecciones de compatibilidad de la sección 5.2.
func redirect(p string) (string, int, bool) {
	if p == "/items" {
		return "/search", http.StatusPermanentRedirect, true
	}
	if m := labelRe.FindStringSubmatch(p); m != nil {
		return "/tag/" + m[1], http.StatusPermanentRedirect, true
	}
	if m := assetRe.FindStringSubmatch(p); m != nil {
		return "/assets/" + m[1], http.StatusMovedPermanently, true
	}
	return "", 0, false
}

var (
	scriptRe = regexp.MustCompile(`(?is)<script([^>]*)>(.*?)</script>`)
	srcRe    = regexp.MustCompile(`(?i)\ssrc\s*=`)
	typeRe   = regexp.MustCompile(`(?i)\stype\s*=\s*["']?([^"'\s>]+)`)
)

// InlineScriptHashes devuelve los hashes CSP ('sha256-...') de los scripts
// en línea ejecutables del HTML y del import map. Los bloques JSON
// (`type="application/json"`) no se ejecutan y no necesitan hash.
func InlineScriptHashes(html []byte) []string {
	seen := map[string]bool{}
	var out []string
	for _, m := range scriptRe.FindAllSubmatch(html, -1) {
		attrs, body := m[1], m[2]
		if srcRe.Match(attrs) || len(body) == 0 {
			continue
		}
		if t := typeRe.FindSubmatch(attrs); t != nil {
			typ := strings.ToLower(string(t[1]))
			// importmap no ejecuta código, pero Chrome exige que script-src lo
			// autorice (Nuxt 4.7 lo genera en línea); el hash fija ese mapa.
			if typ != "module" && typ != "text/javascript" && typ != "application/javascript" && typ != "importmap" {
				continue
			}
		}
		sum := sha256.Sum256(body)
		h := "'sha256-" + base64.StdEncoding.EncodeToString(sum[:]) + "'"
		if !seen[h] {
			seen[h] = true
			out = append(out, h)
		}
	}
	sort.Strings(out)
	return out
}

// BuildCSP construye la política de la SPA (OWASP A05, ASVS V14.4):
//   - script-src: el propio origen, los scripts en línea por hash y
//     'wasm-unsafe-eval' para el detector de códigos de barras (WASM).
//   - connect-src/img-src: el propio origen más api.iconify.design (búsqueda
//     de iconos del selector de ubicaciones, sección 5.4.5).
//   - style-src 'unsafe-inline': Vue y Fabric.js fijan estilos en línea
//     (posiciones, matrix3d del escáner AR); no permite ejecutar código.
func BuildCSP(index []byte) string {
	scripts := append([]string{"'self'", "'wasm-unsafe-eval'"}, InlineScriptHashes(index)...)
	return strings.Join([]string{
		"default-src 'self'",
		"script-src " + strings.Join(scripts, " "),
		"style-src 'self' 'unsafe-inline'",
		"img-src 'self' data: blob: https://api.iconify.design",
		"connect-src 'self' https://api.iconify.design",
		"font-src 'self' data:",
		"media-src 'self' blob:",
		"worker-src 'self' blob:",
		"manifest-src 'self'",
		"object-src 'none'",
		"base-uri 'none'",
		"form-action 'self'",
		"frame-ancestors 'none'",
	}, "; ")
}

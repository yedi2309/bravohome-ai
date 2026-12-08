// Package apidocs sirve el contrato OpenAPI 3 de la API y Swagger UI
// (sección 4.3 A): GET /swagger/doc.json y GET /swagger/*.
//
// openapi.json es código generado (task generate: swag v2 + typegen) y se
// embebe en el binario. Swagger UI se sirve desde swaggo/files con un
// inicializador propio, de modo que la página no necesita scripts en línea y
// funciona con una CSP estricta.
package apidocs

import (
	_ "embed" // openapi.json embebido
	"io/fs"
	"net/http"
	"strings"

	swaggerFiles "github.com/swaggo/files/v2"
)

// Spec es el documento OpenAPI normalizado.
//
//go:embed openapi.json
var Spec []byte

// initializer sustituye al de swagger-ui (que apunta a la tienda de ejemplo).
const initializer = `window.onload = function () {
  window.ui = SwaggerUIBundle({
    url: "./doc.json",
    dom_id: "#swagger-ui",
    deepLinking: true,
    presets: [SwaggerUIBundle.presets.apis, SwaggerUIStandalonePreset],
    plugins: [SwaggerUIBundle.plugins.DownloadUrl],
    layout: "StandaloneLayout",
    withCredentials: true
  });
};
`

// csp permite solo recursos del propio origen. Swagger UI aplica estilos en
// línea a sus componentes, así que style-src admite 'unsafe-inline'.
const csp = "default-src 'none'; script-src 'self'; style-src 'self' 'unsafe-inline'; " +
	"img-src 'self' data:; connect-src 'self'; font-src 'self'; frame-ancestors 'none'; " +
	"base-uri 'none'; form-action 'none'"

// Handler sirve la UI y el documento. Se monta en /swagger/*.
func Handler() http.Handler {
	files := http.FileServerFS(swaggerFiles.FS)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Content-Security-Policy", csp)
		name := strings.TrimPrefix(r.URL.Path, "/swagger/")
		switch name {
		case "", "/swagger":
			http.Redirect(w, r, "/swagger/index.html", http.StatusMovedPermanently)
		case "doc.json":
			h.Set("Content-Type", "application/json; charset=utf-8")
			h.Set("Cache-Control", "no-cache")
			_, _ = w.Write(Spec)
		case "swagger-initializer.js":
			h.Set("Content-Type", "text/javascript; charset=utf-8")
			h.Set("Cache-Control", "no-cache")
			_, _ = w.Write([]byte(initializer))
		case "index.html":
			// FileServer redirige index.html a "./"; se sirve directamente.
			b, err := fs.ReadFile(swaggerFiles.FS, "index.html")
			if err != nil {
				http.NotFound(w, r)
				return
			}
			h.Set("Content-Type", "text/html; charset=utf-8")
			_, _ = w.Write(b)
		default:
			if strings.HasSuffix(name, ".map") {
				http.NotFound(w, r)
				return
			}
			r2 := r.Clone(r.Context())
			r2.URL.Path = "/" + name
			files.ServeHTTP(w, r2)
		}
	})
}

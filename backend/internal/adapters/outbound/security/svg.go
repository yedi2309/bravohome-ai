package security

import (
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strings"

	"github.com/yedi2309/bravohome-ai/backend/internal/application/ports/out"
)

// Límites del sanitizador.
const (
	MaxSVGBytes = 1 << 20
	maxSVGDepth = 64
)

// ErrUnsafeSVG indica un SVG que no se puede sanear (no es SVG, DTD,
// demasiado grande o mal formado).
var ErrUnsafeSVG = errors.New("security: unsafe or invalid svg")

const (
	nsSVG   = "http://www.w3.org/2000/svg"
	nsXLink = "http://www.w3.org/1999/xlink"
)

// svgElements es la lista de elementos permitidos. Todo lo demás (script,
// foreignObject, style, iframe, animate*, set, a, ...) se elimina junto con
// su contenido.
var svgElements = map[string]bool{
	"svg": true, "g": true, "defs": true, "symbol": true, "use": true, "title": true, "desc": true,
	"path": true, "rect": true, "circle": true, "ellipse": true, "line": true, "polyline": true, "polygon": true,
	"text": true, "tspan": true, "textPath": true, "image": true,
	"linearGradient": true, "radialGradient": true, "stop": true, "pattern": true,
	"clipPath": true, "mask": true, "marker": true,
	"filter": true, "feGaussianBlur": true, "feOffset": true, "feBlend": true, "feColorMatrix": true,
	"feFlood": true, "feComposite": true, "feMerge": true, "feMergeNode": true, "feDropShadow": true,
}

var (
	// urlRef busca referencias url(...) en atributos de presentación y style.
	urlRef = regexp.MustCompile(`(?i)url\s*\(\s*['"]?\s*([^'")\s]*)`)
	// safeDataImage admite imágenes raster embebidas, nunca SVG ni HTML.
	safeDataImage = regexp.MustCompile(`(?i)^data:image/(png|jpe?g|gif|webp);base64,[a-z0-9+/=\s]+$`)
	dangerousCSS  = regexp.MustCompile(`(?i)(expression\s*\(|javascript:|vbscript:|@import|behavior\s*:|-moz-binding)`)
)

// SVGSanitizer implementa out.SVGSanitizer con una lista de elementos y
// atributos permitidos.
type SVGSanitizer struct{}

var _ out.SVGSanitizer = SVGSanitizer{}

// Sanitize devuelve el SVG saneado: sin scripts, manejadores on*,
// foreignObject, DTD/entidades ni URIs javascript:/data: o externas.
func (SVGSanitizer) Sanitize(svg []byte) ([]byte, error) {
	if len(svg) == 0 || len(svg) > MaxSVGBytes {
		return nil, ErrUnsafeSVG
	}
	dec := xml.NewDecoder(bytes.NewReader(svg))
	dec.Strict = true
	var (
		buf      bytes.Buffer
		depth    int
		skip     int // >0: dentro de un elemento eliminado
		rootSeen bool
	)
	for {
		tok, err := dec.Token()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("%w: %w", ErrUnsafeSVG, err)
		}
		switch t := tok.(type) {
		case xml.Directive:
			// DOCTYPE/ENTITY: XXE y "billion laughs".
			return nil, fmt.Errorf("%w: DTD not allowed", ErrUnsafeSVG)
		case xml.ProcInst, xml.Comment:
			continue
		case xml.StartElement:
			depth++
			if depth > maxSVGDepth {
				return nil, fmt.Errorf("%w: nesting too deep", ErrUnsafeSVG)
			}
			if !rootSeen {
				if t.Name.Local != "svg" || (t.Name.Space != nsSVG && t.Name.Space != "") {
					return nil, fmt.Errorf("%w: root element must be svg", ErrUnsafeSVG)
				}
				rootSeen = true
			} else if depth == 1 {
				return nil, fmt.Errorf("%w: multiple root elements", ErrUnsafeSVG)
			}
			if skip > 0 || !allowedElement(t.Name) {
				skip++
				continue
			}
			writeStart(&buf, t)
		case xml.EndElement:
			depth--
			if skip > 0 {
				skip--
				continue
			}
			buf.WriteString("</" + t.Name.Local + ">")
		case xml.CharData:
			if skip > 0 || depth == 0 {
				continue
			}
			if err := xml.EscapeText(&buf, t); err != nil {
				return nil, err
			}
		}
	}
	if !rootSeen {
		return nil, fmt.Errorf("%w: no svg element", ErrUnsafeSVG)
	}
	return buf.Bytes(), nil
}

func allowedElement(n xml.Name) bool {
	return (n.Space == nsSVG || n.Space == "") && svgElements[n.Local]
}

func writeStart(buf *bytes.Buffer, t xml.StartElement) {
	buf.WriteString("<" + t.Name.Local)
	if t.Name.Local == "svg" {
		buf.WriteString(` xmlns="` + nsSVG + `" xmlns:xlink="` + nsXLink + `"`)
	}
	for _, a := range t.Attr {
		name, ok := attrName(a.Name)
		if !ok || !safeAttr(name, a.Value) {
			continue
		}
		buf.WriteString(" " + name + `="`)
		_ = xml.EscapeText(buf, []byte(a.Value))
		buf.WriteByte('"')
	}
	buf.WriteByte('>')
}

// attrName normaliza el nombre de un atributo. Se descartan las
// declaraciones de espacios de nombres (se reescriben en la raíz) y los
// atributos de espacios desconocidos.
func attrName(n xml.Name) (string, bool) {
	switch n.Space {
	case "":
		if n.Local == "xmlns" {
			return "", false
		}
		return n.Local, true
	case nsXLink, "xlink":
		return "xlink:" + n.Local, true
	case "http://www.w3.org/XML/1998/namespace", "xml":
		return "xml:" + n.Local, true
	default:
		return "", false
	}
}

func safeAttr(name, value string) bool {
	lname := strings.ToLower(name)
	if strings.HasPrefix(lname, "on") {
		return false
	}
	v := normalizeURI(value)
	if strings.Contains(v, "javascript:") || strings.Contains(v, "vbscript:") {
		return false
	}
	switch lname {
	case "href", "xlink:href":
		return strings.HasPrefix(strings.TrimSpace(value), "#") || safeDataImage.MatchString(strings.TrimSpace(value))
	case "style":
		if dangerousCSS.MatchString(value) {
			return false
		}
	}
	// Cualquier url(...) debe ser una referencia interna "#id".
	for _, m := range urlRef.FindAllStringSubmatch(value, -1) {
		if !strings.HasPrefix(m[1], "#") {
			return false
		}
	}
	return true
}

// normalizeURI elimina espacios, controles y entidades numéricas típicas de
// la ofuscación ("java\tscript:", "jav&#x09;ascript:") y pasa a minúsculas.
func normalizeURI(v string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(v) {
		if r <= ' ' || r == 0x7f {
			continue
		}
		b.WriteRune(r)
	}
	return b.String()
}

package security

import (
	"errors"
	"regexp"
	"strings"
	"testing"
)

const okSVG = `<svg xmlns="http://www.w3.org/2000/svg" xmlns:xlink="http://www.w3.org/1999/xlink" viewBox="0 0 24 24">` +
	`<defs><linearGradient id="g"><stop offset="0" stop-color="#fff"/></linearGradient></defs>` +
	`<path d="M0 0h24v24H0z" fill="url(#g)"/><use xlink:href="#g"/><title>Caja &amp; cajón</title></svg>`

func TestSanitizeKeepsSafeContent(t *testing.T) {
	got, err := SVGSanitizer{}.Sanitize([]byte(okSVG))

	if err != nil {
		t.Fatal(err)
	}
	s := string(got)
	for _, want := range []string{`viewBox="0 0 24 24"`, `fill="url(#g)"`, `xlink:href="#g"`, `<path d=`, `Caja &amp; cajón`} {
		if !strings.Contains(s, want) {
			t.Errorf("missing %q in %s", want, s)
		}
	}
}

func TestSanitizeRemovesActiveContent(t *testing.T) {
	cases := map[string]string{
		"script":          `<svg xmlns="http://www.w3.org/2000/svg"><script>alert(1)</script><circle r="1"/></svg>`,
		"onload":          `<svg xmlns="http://www.w3.org/2000/svg" onload="alert(1)"><circle r="1"/></svg>`,
		"ONCLICK":         `<svg xmlns="http://www.w3.org/2000/svg"><circle ONCLICK="alert(1)" r="1"/></svg>`,
		"foreignObject":   `<svg xmlns="http://www.w3.org/2000/svg"><foreignObject><body xmlns="http://www.w3.org/1999/xhtml"><img src="x" onerror="alert(1)"/></body></foreignObject></svg>`,
		"javascript href": `<svg xmlns="http://www.w3.org/2000/svg" xmlns:xlink="http://www.w3.org/1999/xlink"><a xlink:href="javascript:alert(1)"><circle r="1"/></a><use href="java&#x09;script:alert(1)"/></svg>`,
		"external use":    `<svg xmlns="http://www.w3.org/2000/svg"><use href="https://evil.example/x.svg#a"/></svg>`,
		"data svg image":  `<svg xmlns="http://www.w3.org/2000/svg"><image href="data:image/svg+xml;base64,PHN2Zz48L3N2Zz4="/></svg>`,
		"style element":   `<svg xmlns="http://www.w3.org/2000/svg"><style>@import url(https://evil.example/x.css)</style></svg>`,
		"css expression":  `<svg xmlns="http://www.w3.org/2000/svg"><rect style="width:expression(alert(1))"/></svg>`,
		"external url()":  `<svg xmlns="http://www.w3.org/2000/svg"><rect fill="url(https://evil.example/track)"/></svg>`,
		"animate set":     `<svg xmlns="http://www.w3.org/2000/svg"><set attributeName="href" to="javascript:alert(1)"/><animate attributeName="href" values="javascript:alert(1)"/></svg>`,
		"iframe":          `<svg xmlns="http://www.w3.org/2000/svg"><iframe src="https://evil.example"/></svg>`,
	}
	for name, in := range cases {
		t.Run(name, func(t *testing.T) {
			got, err := SVGSanitizer{}.Sanitize([]byte(in))
			if err != nil {
				t.Fatal(err)
			}
			s := strings.ToLower(string(got))
			for _, bad := range []string{"<script", "alert", "onload", "onclick", "foreignobject", "evil.example", "expression", "<style", "<set", "<animate", "<iframe", "<a ", "svg+xml"} {
				if strings.Contains(s, bad) {
					t.Fatalf("%q survived in %s", bad, got)
				}
			}
		})
	}
}

func TestSanitizeAllowsRasterDataImage(t *testing.T) {
	in := `<svg xmlns="http://www.w3.org/2000/svg"><image href="data:image/png;base64,iVBORw0KGgo="/></svg>`

	got, err := SVGSanitizer{}.Sanitize([]byte(in))

	if err != nil || !strings.Contains(string(got), "data:image/png;base64,iVBORw0KGgo=") {
		t.Fatalf("got %s err=%v", got, err)
	}
}

func TestSanitizeRejectsInvalidInput(t *testing.T) {
	cases := map[string]string{
		"empty":       "",
		"not svg":     `<html><body/></html>`,
		"doctype xxe": `<?xml version="1.0"?><!DOCTYPE svg [<!ENTITY x SYSTEM "file:///etc/passwd">]><svg xmlns="http://www.w3.org/2000/svg"><text>&x;</text></svg>`,
		"two roots":   `<svg xmlns="http://www.w3.org/2000/svg"/><svg xmlns="http://www.w3.org/2000/svg"/>`,
		"malformed":   `<svg xmlns="http://www.w3.org/2000/svg"><g></svg>`,
		"too deep":    `<svg xmlns="http://www.w3.org/2000/svg">` + strings.Repeat("<g>", 70) + strings.Repeat("</g>", 70) + `</svg>`,
		"too big":     `<svg xmlns="http://www.w3.org/2000/svg">` + strings.Repeat(" ", MaxSVGBytes) + `</svg>`,
	}
	for name, in := range cases {
		t.Run(name, func(t *testing.T) {
			if _, err := (SVGSanitizer{}).Sanitize([]byte(in)); !errors.Is(err, ErrUnsafeSVG) {
				t.Fatalf("expected ErrUnsafeSVG, got %v", err)
			}
		})
	}
}

var (
	onAttr = regexp.MustCompile(`\son[a-z0-9_-]*="`)
	jsAttr = regexp.MustCompile(`="[^"]*(javascript|vbscript):`)
)

// FuzzSanitizeSVG: la salida nunca contiene contenido activo y es estable
// (sanear dos veces da el mismo resultado).
func FuzzSanitizeSVG(f *testing.F) {
	f.Add(okSVG)
	f.Add(`<svg xmlns="http://www.w3.org/2000/svg" onload="x"><script>x</script></svg>`)
	f.Add(`<svg><a href="javascript:x"/><use href="  JaVaScRiPt:x"/></svg>`)
	f.Fuzz(func(t *testing.T, in string) {
		got, err := SVGSanitizer{}.Sanitize([]byte(in))
		if err != nil {
			return
		}
		low := strings.ToLower(string(got))
		for _, bad := range []string{"<script", "<foreignobject", "<style", "<iframe"} {
			if strings.Contains(low, bad) {
				t.Fatalf("%q in output %q", bad, got)
			}
		}
		if onAttr.MatchString(low) || jsAttr.MatchString(normalizeURI(low)) {
			t.Fatalf("event handler in output %q", got)
		}
		again, err := SVGSanitizer{}.Sanitize(got)
		if err != nil || string(again) != string(got) {
			t.Fatalf("not idempotent: %q -> %q (%v)", got, again, err)
		}
	})
}

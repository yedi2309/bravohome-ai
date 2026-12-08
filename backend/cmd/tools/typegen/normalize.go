package main

import (
	"fmt"
	"slices"
	"sort"
	"strings"
)

// doc es un documento OpenAPI como árbol JSON genérico: así se conserva todo
// lo que swag genera y encoding/json lo vuelve a escribir con claves ordenadas.
type doc = map[string]any

const refPrefix = "#/components/schemas/"

// normalize corrige la salida de swag v2 y la enriquece con el código Go:
//
//  1. Los formularios multipart que swag emite como oneOf en
//     application/x-www-form-urlencoded pasan a un objeto multipart/form-data
//     con un campo por parámetro (los ficheros, string binary y obligatorios),
//     y los cuerpos JSON que emite como oneOf [{type: object}, {$ref}] pasan
//     a ser el $ref.
//  2. Los campos puntero de los DTOs y los marcados con la extensión
//     x-nullable se declaran anulables ("null").
//  3. En los esquemas que solo se usan en respuestas, "required" pasa a ser la
//     lista de campos que el JSON siempre incluye (todos salvo omitempty).
//
// Devuelve un error si un esquema de los paquetes de DTOs no tiene struct Go o
// si alguna referencia $ref no existe.
func normalize(d doc, idx goIndex, dup map[string]bool, dtoPkgs []string) error {
	fixMultipart(d)
	fixJSONBodies(d)
	schemas := mapAt(d, "components", "schemas")
	if schemas == nil {
		return fmt.Errorf("el documento no tiene components.schemas")
	}
	respOnly := responseOnly(d, schemas)
	for _, name := range sortedKeys(schemas) {
		sc := schemas[name].(doc)
		pkg, _, _ := strings.Cut(name, ".")
		if !slices.Contains(dtoPkgs, pkg) || sc["properties"] == nil {
			continue
		}
		if dup[name] {
			return fmt.Errorf("el esquema %s coincide con varios structs Go", name)
		}
		st, ok := idx[name]
		if !ok {
			return fmt.Errorf("el esquema %s no tiene struct Go", name)
		}
		props := sc["properties"].(doc)
		var required []string
		for _, f := range st.Fields {
			p, ok := props[f.JSON].(doc)
			if !ok {
				continue
			}
			// x-nullable lo declaran los tipos propios que admiten null sin
			// ser punteros (v1.OptionalID).
			if _, ext := p["x-nullable"]; f.Pointer || ext {
				delete(p, "x-nullable")
				props[f.JSON] = nullable(p)
			}
			if !f.OmitEmpty {
				required = append(required, f.JSON)
			}
		}
		if respOnly[name] {
			sort.Strings(required)
			if len(required) > 0 {
				sc["required"] = toAny(required)
			} else {
				delete(sc, "required")
			}
		}
	}
	return checkRefs(d, schemas)
}

// fixMultipart reescribe los cuerpos de formulario de swag v2 (ver normalize).
func fixMultipart(d doc) {
	for _, op := range operations(d) {
		body, _ := op.op["requestBody"].(doc)
		content, _ := body["content"].(doc)
		form, _ := content["application/x-www-form-urlencoded"].(doc)
		if _, multipart := content["multipart/form-data"]; form == nil || !multipart {
			continue
		}
		schema, _ := form["schema"].(doc)
		parts, _ := schema["oneOf"].([]any)
		descs := strings.Split(fmt.Sprint(body["description"]), " | ")
		props := doc{}
		var required []string
		for i, raw := range parts {
			p, _ := raw.(doc)
			title := fmt.Sprint(p["title"])
			prop := doc{"type": p["type"]}
			if p["type"] == "file" {
				prop = doc{"type": "string", "format": "binary"}
				required = append(required, title)
			}
			if len(descs) == len(parts) {
				prop["description"] = descs[i]
			}
			props[title] = prop
		}
		out := doc{"type": "object", "properties": props}
		if len(required) > 0 {
			out["required"] = toAny(required)
		}
		content["multipart/form-data"] = doc{"schema": out}
		delete(content, "application/x-www-form-urlencoded")
		body["required"] = true
		delete(body, "description")
	}
}

// fixJSONBodies elimina la alternativa genérica {type: object} que swag v2
// añade a cada cuerpo JSON declarado con @Param body; si solo queda una
// alternativa, el oneOf se sustituye por ella.
func fixJSONBodies(d doc) {
	for _, op := range operations(d) {
		body, _ := op.op["requestBody"].(doc)
		content, _ := body["content"].(doc)
		media, _ := content["application/json"].(doc)
		schema, _ := media["schema"].(doc)
		alts, ok := schema["oneOf"].([]any)
		if !ok {
			continue
		}
		var kept []any
		for _, a := range alts {
			if ad, _ := a.(doc); len(ad) == 1 && ad["type"] == "object" {
				continue
			}
			kept = append(kept, a)
		}
		switch len(kept) {
		case 0:
			media["schema"] = doc{"type": "object"}
		case 1:
			only, _ := kept[0].(doc)
			delete(only, "summary")
			delete(only, "description")
			media["schema"] = only
		default:
			schema["oneOf"] = kept
		}
	}
}

// nullable añade "null" a los tipos admitidos (OpenAPI 3.1).
func nullable(p doc) doc {
	switch t := p["type"].(type) {
	case string:
		p["type"] = []any{t, "null"}
		return p
	case []any:
		if !slices.Contains(t, any("null")) {
			p["type"] = append(t, "null")
		}
		return p
	}
	if ref, ok := p["$ref"]; ok {
		out := doc{"anyOf": []any{doc{"$ref": ref}, doc{"type": "null"}}}
		if desc, ok := p["description"]; ok {
			out["description"] = desc
		}
		return out
	}
	return p
}

// responseOnly devuelve los esquemas que se alcanzan desde alguna respuesta y
// desde ningún cuerpo de petición ni parámetro.
func responseOnly(d doc, schemas doc) map[string]bool {
	req, resp := map[string]bool{}, map[string]bool{}
	for _, op := range operations(d) {
		collectRefs(op.op["requestBody"], schemas, req)
		collectRefs(op.op["parameters"], schemas, req)
		collectRefs(op.op["responses"], schemas, resp)
	}
	out := map[string]bool{}
	for n := range resp {
		if !req[n] {
			out[n] = true
		}
	}
	return out
}

// collectRefs recorre v y añade a seen los esquemas referenciados, también
// los alcanzados de forma transitiva.
func collectRefs(v any, schemas doc, seen map[string]bool) {
	switch t := v.(type) {
	case doc:
		if ref, ok := t["$ref"].(string); ok && strings.HasPrefix(ref, refPrefix) {
			name := strings.TrimPrefix(ref, refPrefix)
			if !seen[name] {
				seen[name] = true
				collectRefs(schemas[name], schemas, seen)
			}
		}
		for _, k := range sortedKeys(t) {
			collectRefs(t[k], schemas, seen)
		}
	case []any:
		for _, e := range t {
			collectRefs(e, schemas, seen)
		}
	}
}

func checkRefs(d doc, schemas doc) error {
	var missing []string
	var walk func(v any)
	walk = func(v any) {
		switch t := v.(type) {
		case doc:
			if ref, ok := t["$ref"].(string); ok {
				name := strings.TrimPrefix(ref, refPrefix)
				if !strings.HasPrefix(ref, refPrefix) || schemas[name] == nil {
					missing = append(missing, ref)
				}
			}
			for _, e := range t {
				walk(e)
			}
		case []any:
			for _, e := range t {
				walk(e)
			}
		}
	}
	walk(d)
	if len(missing) > 0 {
		sort.Strings(missing)
		return fmt.Errorf("referencias $ref sin esquema: %s", strings.Join(slices.Compact(missing), ", "))
	}
	return nil
}

// operation es una operación HTTP del documento.
type operation struct {
	method, path string
	op           doc
}

var httpMethods = []string{"get", "put", "post", "delete", "options", "head", "patch", "trace"}

// operations devuelve las operaciones en orden estable (ruta, método).
func operations(d doc) []operation {
	paths, _ := d["paths"].(doc)
	var out []operation
	for _, p := range sortedKeys(paths) {
		item, _ := paths[p].(doc)
		for _, m := range httpMethods {
			if op, ok := item[m].(doc); ok {
				out = append(out, operation{method: m, path: p, op: op})
			}
		}
	}
	return out
}

func mapAt(d doc, keys ...string) doc {
	cur := d
	for _, k := range keys {
		next, ok := cur[k].(doc)
		if !ok {
			return nil
		}
		cur = next
	}
	return cur
}

func sortedKeys(m doc) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

func toAny(s []string) []any {
	out := make([]any, len(s))
	for i, v := range s {
		out[i] = v
	}
	return out
}

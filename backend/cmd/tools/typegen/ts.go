package main

import (
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

const tsHeader = `/* eslint-disable */
// Código generado por backend/cmd/tools/typegen a partir de docs/api/openapi.json.
// NO EDITAR A MANO: regenerar con "task generate" (AGENT.md, regla 8).

`

var identRe = regexp.MustCompile(`^[A-Za-z_$][A-Za-z0-9_$]*$`)

// tsNames asocia "paquete.Tipo" a "Tipo" y falla si dos esquemas colisionan.
func tsNames(schemas doc) (map[string]string, error) {
	names := map[string]string{}
	owner := map[string]string{}
	for _, full := range sortedKeys(schemas) {
		short := full
		if i := strings.LastIndex(full, "."); i >= 0 {
			short = full[i+1:]
		}
		short = strings.Map(func(r rune) rune {
			if r == '_' || r == '$' || ('0' <= r && r <= '9') || ('a' <= r && r <= 'z') || ('A' <= r && r <= 'Z') {
				return r
			}
			return -1
		}, short)
		if !identRe.MatchString(short) {
			return nil, fmt.Errorf("el esquema %s no da un identificador TypeScript válido", full)
		}
		if prev, ok := owner[short]; ok {
			return nil, fmt.Errorf("los esquemas %s y %s generan el mismo tipo %s", prev, full, short)
		}
		owner[short] = full
		names[full] = short
	}
	return names, nil
}

// generateTS emite un tipo TypeScript por esquema, en orden alfabético.
func generateTS(d doc) (string, error) {
	schemas := mapAt(d, "components", "schemas")
	names, err := tsNames(schemas)
	if err != nil {
		return "", err
	}
	g := tsGen{names: names}
	var b strings.Builder
	b.WriteString(tsHeader)
	order := sortedKeys(schemas)
	sort.SliceStable(order, func(i, j int) bool { return names[order[i]] < names[order[j]] })
	for _, full := range order {
		sc, _ := schemas[full].(doc)
		name := names[full]
		writeDoc(&b, "", sc["description"])
		props, isObject := sc["properties"].(doc)
		if isObject || sc["type"] == "object" && sc["additionalProperties"] == nil {
			fmt.Fprintf(&b, "export interface %s ", name)
			b.WriteString(g.object(props, requiredSet(sc), ""))
			b.WriteString("\n\n")
			continue
		}
		t, err := g.typeOf(sc)
		if err != nil {
			return "", fmt.Errorf("%s: %w", full, err)
		}
		fmt.Fprintf(&b, "export type %s = %s;\n\n", name, t)
	}
	if g.err != nil {
		return "", g.err
	}
	return strings.TrimRight(b.String(), "\n") + "\n", nil
}

type tsGen struct {
	names map[string]string
	err   error
}

func (g *tsGen) object(props doc, required map[string]bool, indent string) string {
	if len(props) == 0 {
		return "{}"
	}
	var b strings.Builder
	b.WriteString("{\n")
	for _, k := range sortedKeys(props) {
		p, _ := props[k].(doc)
		writeDoc(&b, indent+"  ", p["description"])
		key := k
		if !identRe.MatchString(k) {
			key = strconv.Quote(k)
		}
		opt := "?"
		if required[k] {
			opt = ""
		}
		t, err := g.typeOfIndented(p, indent+"  ")
		if err != nil && g.err == nil {
			g.err = fmt.Errorf("propiedad %s: %w", k, err)
		}
		fmt.Fprintf(&b, "%s  %s%s: %s;\n", indent, key, opt, t)
	}
	b.WriteString(indent + "}")
	return b.String()
}

func (g *tsGen) typeOf(s doc) (string, error) { return g.typeOfIndented(s, "") }

func (g *tsGen) typeOfIndented(s doc, indent string) (string, error) {
	if ref, ok := s["$ref"].(string); ok {
		name, ok := g.names[strings.TrimPrefix(ref, refPrefix)]
		if !ok {
			return "", fmt.Errorf("referencia desconocida %s", ref)
		}
		return name, nil
	}
	for _, key := range []string{"anyOf", "oneOf"} {
		if alts, ok := s[key].([]any); ok {
			parts := make([]string, 0, len(alts))
			for _, a := range alts {
				ad, _ := a.(doc)
				t, err := g.typeOfIndented(ad, indent)
				if err != nil {
					return "", err
				}
				parts = append(parts, t)
			}
			return union(parts), nil
		}
	}
	if enum, ok := s["enum"].([]any); ok {
		parts := make([]string, 0, len(enum))
		for _, e := range enum {
			switch v := e.(type) {
			case string:
				parts = append(parts, strconv.Quote(v))
			case nil:
				parts = append(parts, "null")
			default:
				parts = append(parts, fmt.Sprint(v))
			}
		}
		return union(parts), nil
	}
	switch t := s["type"].(type) {
	case []any:
		parts := make([]string, 0, len(t))
		for _, one := range t {
			c := doc{}
			for k, v := range s {
				c[k] = v
			}
			c["type"] = one
			ts, err := g.typeOfIndented(c, indent)
			if err != nil {
				return "", err
			}
			parts = append(parts, ts)
		}
		return union(parts), nil
	case string:
		switch t {
		case "string":
			if s["format"] == "binary" {
				return "Blob", nil
			}
			return "string", nil
		case "integer", "number":
			return "number", nil
		case "boolean":
			return "boolean", nil
		case "null":
			return "null", nil
		case "array":
			items, _ := s["items"].(doc)
			it, err := g.typeOfIndented(items, indent)
			if err != nil {
				return "", err
			}
			if strings.ContainsAny(it, "|&") {
				it = "(" + it + ")"
			}
			return it + "[]", nil
		case "object":
			if props, ok := s["properties"].(doc); ok {
				return g.object(props, requiredSet(s), indent), nil
			}
			if ap, ok := s["additionalProperties"].(doc); ok && len(ap) > 0 {
				v, err := g.typeOfIndented(ap, indent)
				if err != nil {
					return "", err
				}
				return "Record<string, " + v + ">", nil
			}
			return "Record<string, unknown>", nil
		}
		return "", fmt.Errorf("tipo OpenAPI no soportado %q", t)
	}
	return "unknown", nil
}

func union(parts []string) string {
	seen := map[string]bool{}
	out := parts[:0:0]
	for _, p := range parts {
		if !seen[p] {
			seen[p] = true
			out = append(out, p)
		}
	}
	return strings.Join(out, " | ")
}

func requiredSet(s doc) map[string]bool {
	out := map[string]bool{}
	if req, ok := s["required"].([]any); ok {
		for _, r := range req {
			out[fmt.Sprint(r)] = true
		}
	}
	return out
}

func writeDoc(b *strings.Builder, indent string, desc any) {
	s, ok := desc.(string)
	if !ok || strings.TrimSpace(s) == "" {
		return
	}
	s = strings.ReplaceAll(s, "*/", "* /")
	lines := strings.Split(strings.TrimSpace(s), "\n")
	if len(lines) == 1 {
		fmt.Fprintf(b, "%s/** %s */\n", indent, lines[0])
		return
	}
	fmt.Fprintf(b, "%s/**\n", indent)
	for _, l := range lines {
		fmt.Fprintf(b, "%s * %s\n", indent, strings.TrimRight(l, " "))
	}
	fmt.Fprintf(b, "%s */\n", indent)
}

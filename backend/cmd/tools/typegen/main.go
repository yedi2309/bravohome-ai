// Command typegen convierte la salida en bruto de swag v2 en el contrato
// publicado de la API y en los tipos TypeScript del frontend:
//
//	swag (.data/swag/swagger.json)
//	  -> normalize (multipart, campos anulables, required de respuestas)
//	  -> internal/adapters/inbound/http/apidocs/openapi.json (Swagger UI)
//	  -> ../docs/api/openapi.json                            (Docs as Code)
//	  -> ../frontend/adapters/api/types/data-contracts.ts    (SPA)
//
// Con -check no escribe nada y falla si algún fichero está desactualizado
// (gate de CI contra contratos editados a mano o sin regenerar).
//
//	go run ./cmd/tools/typegen
//	go run ./cmd/tools/typegen -check
package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

type config struct {
	in       string
	specOuts []string
	tsOut    string
	goRoots  []string
	dtoPkgs  []string
	check    bool
}

func main() {
	var cfg config
	var specOuts, goRoots, dtoPkgs string
	flag.StringVar(&cfg.in, "in", ".data/swag/swagger.json", "salida en bruto de swag")
	flag.StringVar(&specOuts, "spec", "internal/adapters/inbound/http/apidocs/openapi.json,../docs/api/openapi.json", "destinos del OpenAPI normalizado (separados por comas)")
	flag.StringVar(&cfg.tsOut, "ts", "../frontend/adapters/api/types/data-contracts.ts", "destino de los tipos TypeScript")
	flag.StringVar(&goRoots, "go", "internal/adapters/inbound/http,internal/domain", "raíces con los structs de los DTOs")
	flag.StringVar(&dtoPkgs, "pkgs", "v1,web", "paquetes cuyos esquemas deben tener struct Go")
	flag.BoolVar(&cfg.check, "check", false, "solo comprobar que los ficheros están al día")
	flag.Parse()
	cfg.specOuts = strings.Split(specOuts, ",")
	cfg.goRoots = strings.Split(goRoots, ",")
	cfg.dtoPkgs = strings.Split(dtoPkgs, ",")
	if err := run(cfg); err != nil {
		fmt.Fprintln(os.Stderr, "typegen:", err)
		os.Exit(1)
	}
}

func run(cfg config) error {
	raw, err := os.ReadFile(cfg.in)
	if err != nil {
		return fmt.Errorf("lee la salida de swag (task swag): %w", err)
	}
	spec, ts, err := build(raw, cfg)
	if err != nil {
		return err
	}
	outputs := map[string][]byte{cfg.tsOut: []byte(ts)}
	for _, p := range cfg.specOuts {
		outputs[p] = spec
	}
	var stale []string
	for path, content := range outputs {
		if cfg.check {
			cur, err := os.ReadFile(path) //nolint:gosec // G304: rutas de los flags de una herramienta de desarrollo.
			if err != nil || !bytes.Equal(normalizeEOL(cur), content) {
				stale = append(stale, path)
			}
			continue
		}
		if err := writeAtomic(path, content); err != nil {
			return err
		}
	}
	if len(stale) > 0 {
		return fmt.Errorf("ficheros desactualizados (ejecuta task generate): %s", strings.Join(stale, ", "))
	}
	return nil
}

// build normaliza el documento de swag y genera el TypeScript.
func build(raw []byte, cfg config) (spec []byte, ts string, err error) {
	var d doc
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	if err := dec.Decode(&d); err != nil {
		return nil, "", fmt.Errorf("JSON de swag inválido: %w", err)
	}
	if v, _ := d["openapi"].(string); !strings.HasPrefix(v, "3.") {
		return nil, "", errors.New("se esperaba OpenAPI 3 (swag v2 con --v3.1)")
	}
	idx, dup, err := scanGo(cfg.goRoots)
	if err != nil {
		return nil, "", err
	}
	if err := normalize(d, idx, dup, cfg.dtoPkgs); err != nil {
		return nil, "", err
	}
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(d); err != nil {
		return nil, "", err
	}
	ts, err = generateTS(d)
	if err != nil {
		return nil, "", err
	}
	return buf.Bytes(), ts, nil
}

func normalizeEOL(b []byte) []byte { return bytes.ReplaceAll(b, []byte("\r\n"), []byte("\n")) }

// writeAtomic escribe en un temporal y renombra: en carpetas sincronizadas
// (Synology Drive) sobrescribir in situ dejó ficheros con bytes NUL.
func writeAtomic(path string, content []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".typegen-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name()) //nolint:errcheck // ya renombrado o a descartar
	if _, err := tmp.Write(content); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}

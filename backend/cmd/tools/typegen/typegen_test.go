package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const dtoSource = `package v1

type Base struct {
	ID string ` + "`json:\"id\"`" + `
}

type ItemResponse struct {
	Base
	Name     string  ` + "`json:\"name\"`" + `
	ParentID *string ` + "`json:\"parentId\"`" + `
	Warning  string  ` + "`json:\"warning,omitempty\"`" + `
	Ref      *Tag    ` + "`json:\"ref\"`" + `
	hidden   int
}

type Tag struct {
	Label string ` + "`json:\"label\"`" + `
}

type ItemRequest struct {
	Name   string  ` + "`json:\"name\"`" + `
	Parent *string ` + "`json:\"parent\"`" + `
	Loc    OptionalID ` + "`json:\"loc\"`" + `
}

type OptionalID struct{ Set bool }
`

const swagJSON = `{
  "openapi": "3.1.0",
  "paths": {
    "/v1/items": {
      "post": {
        "requestBody": {"content": {"application/json": {"schema": {"oneOf": [
          {"type": "object"},
          {"$ref": "#/components/schemas/v1.ItemRequest", "description": "Datos", "summary": "payload"}
        ]}}}},
        "responses": {"200": {"content": {"application/json": {"schema": {"$ref": "#/components/schemas/v1.ItemResponse"}}}}}
      }
    },
    "/v1/items/{id}/file": {
      "post": {
        "requestBody": {
          "description": "Fichero | Foto principal",
          "content": {
            "application/x-www-form-urlencoded": {"schema": {"oneOf": [
              {"title": "file", "type": "file"},
              {"title": "primary", "type": "boolean"}
            ]}},
            "multipart/form-data": {"schema": {"type": "object"}}
          }
        },
        "responses": {"204": {"description": "No Content"}}
      }
    }
  },
  "components": {"schemas": {
    "v1.ItemRequest": {"type": "object", "required": ["name"], "properties": {
      "name": {"type": "string"},
      "parent": {"type": "string"},
      "loc": {"type": "string", "x-nullable": true}
    }},
    "v1.ItemResponse": {"type": "object", "properties": {
      "id": {"type": "string"},
      "name": {"type": "string"},
      "parentId": {"type": "string"},
      "warning": {"type": "string"},
      "ref": {"$ref": "#/components/schemas/v1.Tag"}
    }},
    "v1.Tag": {"type": "object", "properties": {"label": {"type": "string"}}},
    "media.Kind": {"type": "string", "enum": ["photo", "manual"]}
  }}
}`

func fixture(t *testing.T, src string) config {
	t.Helper()
	dir := t.TempDir()
	pkg := filepath.Join(dir, "v1")
	if err := os.MkdirAll(pkg, 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(pkg, "dto.go"), []byte(src), 0o600); err != nil {
		t.Fatal(err)
	}
	return config{goRoots: []string{dir}, dtoPkgs: []string{"v1"}}
}

func buildDoc(t *testing.T, raw string, cfg config) (doc, string) {
	t.Helper()
	spec, ts, err := build([]byte(raw), cfg)
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	var d doc
	if err := json.Unmarshal(spec, &d); err != nil {
		t.Fatal(err)
	}
	return d, ts
}

func schema(d doc, name string) doc { return mapAt(d, "components", "schemas", name) }

func TestResponseSchemaRequiresEveryNonOmitemptyField(t *testing.T) {
	// Arrange
	cfg := fixture(t, dtoSource)

	// Act
	d, _ := buildDoc(t, swagJSON, cfg)

	// Assert
	got, _ := json.Marshal(schema(d, "v1.ItemResponse")["required"])
	if string(got) != `["id","name","parentId","ref"]` {
		t.Fatalf("required = %s", got)
	}
}

func TestPointerFieldsBecomeNullable(t *testing.T) {
	cfg := fixture(t, dtoSource)

	d, ts := buildDoc(t, swagJSON, cfg)

	props := schema(d, "v1.ItemResponse")["properties"].(doc)
	if typ, _ := json.Marshal(props["parentId"].(doc)["type"]); string(typ) != `["string","null"]` {
		t.Fatalf("parentId type = %s", typ)
	}
	if _, ok := props["ref"].(doc)["anyOf"]; !ok {
		t.Fatalf("a nullable $ref must become anyOf, got %v", props["ref"])
	}
	for _, want := range []string{"parentId: string | null;", "ref: Tag | null;", "warning?: string;"} {
		if !strings.Contains(ts, want) {
			t.Errorf("TypeScript lacks %q:\n%s", want, ts)
		}
	}
}

func TestXNullableExtensionIsAppliedAndRemoved(t *testing.T) {
	cfg := fixture(t, dtoSource)

	d, ts := buildDoc(t, swagJSON, cfg)

	loc := schema(d, "v1.ItemRequest")["properties"].(doc)["loc"].(doc)
	if _, ok := loc["x-nullable"]; ok {
		t.Fatal("x-nullable must not be published")
	}
	if !strings.Contains(ts, "loc?: string | null;") {
		t.Fatalf("loc must be optional and nullable:\n%s", ts)
	}
}

func TestRequestSchemaKeepsValidationRequired(t *testing.T) {
	cfg := fixture(t, dtoSource)

	_, ts := buildDoc(t, swagJSON, cfg)

	for _, want := range []string{"export interface ItemRequest {", "  name: string;", "  parent?: string | null;"} {
		if !strings.Contains(ts, want) {
			t.Errorf("TypeScript lacks %q:\n%s", want, ts)
		}
	}
}

func TestMultipartFormIsRebuilt(t *testing.T) {
	cfg := fixture(t, dtoSource)

	d, _ := buildDoc(t, swagJSON, cfg)

	body := mapAt(d, "paths", "/v1/items/{id}/file", "post", "requestBody")
	content := body["content"].(doc)
	if _, ok := content["application/x-www-form-urlencoded"]; ok {
		t.Fatal("urlencoded content must be removed")
	}
	sc := content["multipart/form-data"].(doc)["schema"].(doc)
	file := sc["properties"].(doc)["file"].(doc)
	if file["format"] != "binary" || file["description"] != "Fichero" {
		t.Fatalf("file part = %v", file)
	}
	if req, _ := json.Marshal(sc["required"]); string(req) != `["file"]` {
		t.Fatalf("required = %s", req)
	}
}

func TestJSONBodyOneOfCollapsesToRef(t *testing.T) {
	cfg := fixture(t, dtoSource)

	d, _ := buildDoc(t, swagJSON, cfg)

	sc := mapAt(d, "paths", "/v1/items", "post", "requestBody", "content", "application/json", "schema")
	if len(sc) != 1 || sc["$ref"] != "#/components/schemas/v1.ItemRequest" {
		t.Fatalf("schema = %v, want only the $ref", sc)
	}
}

func TestEnumsBecomeStringUnions(t *testing.T) {
	cfg := fixture(t, dtoSource)

	_, ts := buildDoc(t, swagJSON, cfg)

	if !strings.Contains(ts, `export type Kind = "photo" | "manual";`) {
		t.Fatalf("enum missing:\n%s", ts)
	}
}

func TestOutputIsDeterministic(t *testing.T) {
	cfg := fixture(t, dtoSource)

	a, tsA, errA := build([]byte(swagJSON), cfg)
	b, tsB, errB := build([]byte(swagJSON), cfg)

	if errA != nil || errB != nil || string(a) != string(b) || tsA != tsB {
		t.Fatal("two runs must produce identical output")
	}
}

func TestSchemaWithoutGoStructFails(t *testing.T) {
	cfg := fixture(t, strings.Replace(dtoSource, "type Tag struct", "type Other struct", 1))

	_, _, err := build([]byte(swagJSON), cfg)

	if err == nil || !strings.Contains(err.Error(), "v1.Tag") {
		t.Fatalf("expected missing struct error, got %v", err)
	}
}

func TestDanglingRefFails(t *testing.T) {
	cfg := fixture(t, dtoSource)
	raw := strings.Replace(swagJSON, `"$ref": "#/components/schemas/v1.Tag"`, `"$ref": "#/components/schemas/v1.Gone"`, 1)

	_, _, err := build([]byte(raw), cfg)

	if err == nil || !strings.Contains(err.Error(), "v1.Gone") {
		t.Fatalf("expected dangling ref error, got %v", err)
	}
}

func TestTypeNameCollisionFails(t *testing.T) {
	cfg := fixture(t, dtoSource)
	raw := strings.Replace(swagJSON, `"media.Kind"`, `"media.Tag"`, 1)

	_, _, err := build([]byte(raw), cfg)

	if err == nil || !strings.Contains(err.Error(), "mismo tipo Tag") {
		t.Fatalf("expected collision error, got %v", err)
	}
}

func TestSwaggerTwoIsRejected(t *testing.T) {
	cfg := fixture(t, dtoSource)

	_, _, err := build([]byte(`{"swagger":"2.0"}`), cfg)

	if err == nil {
		t.Fatal("Swagger 2.0 must be rejected")
	}
}

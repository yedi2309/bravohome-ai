package main

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"reflect"
	"strings"
)

// goField describe un campo tal como lo serializa encoding/json.
type goField struct {
	JSON      string
	Pointer   bool
	OmitEmpty bool
}

// goStruct es un struct de los paquetes de DTOs con los campos embebidos del
// mismo paquete ya aplanados.
type goStruct struct {
	Fields []goField
}

// rawStruct es el AST antes de resolver los campos embebidos.
type rawStruct struct {
	pkg  string
	node *ast.StructType
}

// goIndex asocia "paquete.Tipo" (el nombre que swag da al esquema) al struct.
type goIndex map[string]goStruct

// scanGo indexa los structs de los paquetes Go bajo roots, sin tests ni código
// generado. Una clave "paquete.Tipo" duplicada es ambigua y solo es un error
// si algún esquema la usa.
func scanGo(roots []string) (goIndex, map[string]bool, error) {
	raw := map[string]rawStruct{}
	dup := map[string]bool{}
	fset := token.NewFileSet()
	for _, root := range roots {
		err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() {
				if d.Name() == "gen" || d.Name() == "testdata" {
					return filepath.SkipDir
				}
				return nil
			}
			if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
				return nil
			}
			f, err := parser.ParseFile(fset, path, nil, parser.SkipObjectResolution)
			if err != nil {
				return fmt.Errorf("parse %s: %w", path, err)
			}
			pkg := f.Name.Name
			for _, decl := range f.Decls {
				gd, ok := decl.(*ast.GenDecl)
				if !ok || gd.Tok != token.TYPE {
					continue
				}
				for _, spec := range gd.Specs {
					ts := spec.(*ast.TypeSpec)
					st, ok := ts.Type.(*ast.StructType)
					if !ok {
						continue
					}
					key := pkg + "." + ts.Name.Name
					if prev, seen := raw[key]; seen && prev.node != st {
						dup[key] = true
					}
					raw[key] = rawStruct{pkg: pkg, node: st}
				}
			}
			return nil
		})
		if err != nil {
			return nil, nil, err
		}
	}
	idx := goIndex{}
	for key := range raw {
		s, err := flatten(raw, key, map[string]bool{})
		if err != nil {
			return nil, nil, err
		}
		idx[key] = s
	}
	return idx, dup, nil
}

func flatten(raw map[string]rawStruct, key string, visiting map[string]bool) (goStruct, error) {
	if visiting[key] {
		return goStruct{}, fmt.Errorf("embedding cycle at %s", key)
	}
	visiting[key] = true
	defer delete(visiting, key)
	rs := raw[key]
	var out goStruct
	for _, f := range rs.node.Fields.List {
		tag := ""
		if f.Tag != nil {
			tag = reflect.StructTag(strings.Trim(f.Tag.Value, "`")).Get("json")
		}
		if tag == "-" {
			continue
		}
		name, opts, _ := strings.Cut(tag, ",")
		_, isPtr := f.Type.(*ast.StarExpr)
		field := goField{JSON: name, Pointer: isPtr, OmitEmpty: hasOpt(opts, "omitempty") || hasOpt(opts, "omitzero")}

		if len(f.Names) == 0 { // campo embebido
			if name == "" {
				if id, ok := embeddedIdent(f.Type); ok {
					emb, err := flatten(raw, rs.pkg+"."+id, visiting)
					if err != nil {
						return goStruct{}, err
					}
					out.Fields = append(out.Fields, emb.Fields...)
				}
				continue
			}
			out.Fields = append(out.Fields, field)
			continue
		}
		for _, n := range f.Names {
			if !n.IsExported() {
				continue
			}
			ff := field
			if ff.JSON == "" {
				ff.JSON = n.Name
			}
			out.Fields = append(out.Fields, ff)
		}
	}
	return out, nil
}

func embeddedIdent(e ast.Expr) (string, bool) {
	if s, ok := e.(*ast.StarExpr); ok {
		e = s.X
	}
	id, ok := e.(*ast.Ident)
	if !ok {
		return "", false
	}
	return id.Name, true
}

func hasOpt(opts, want string) bool {
	for o := range strings.SplitSeq(opts, ",") {
		if o == want {
			return true
		}
	}
	return false
}

// Package ent agrupa el esquema Ent (schema/), el código generado (gen/, no se
// edita a mano) y los repositorios que implementan los puertos de salida
// (repo/).
//
// Regenerar con `task db:generate` o `go generate ./internal/adapters/outbound/persistence/ent/...`.
package ent

//go:generate go run -mod=mod entgo.io/ent/cmd/ent generate --feature sql/execquery,sql/upsert --target ./gen ./schema

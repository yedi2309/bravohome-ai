// Package sqlite registra el driver SQLite sin CGO (modernc.org/sqlite) con el
// nombre "sqlite3", que es el dialecto que esperan Ent y Goose.
//
// Cada conexión nueva:
//   - activa PRAGMA foreign_keys = ON (SQLite lo trae desactivado);
//   - dispone de la función escalar determinista bh_fold(text), que pliega
//     acentos y mayúsculas para búsquedas insensibles a diacríticos.
//
// Basta con importar el paquete (también con _) para registrar el driver.
package sqlite

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"fmt"
	"net/url"
	"strings"
	"unicode"

	"golang.org/x/text/runes"
	"golang.org/x/text/transform"
	"golang.org/x/text/unicode/norm"
	msqlite "modernc.org/sqlite"
)

// DriverName es el nombre con el que se registra el driver.
const DriverName = "sqlite3"

// FoldFunction es el nombre de la función SQL de plegado.
const FoldFunction = "bh_fold"

// unsupportedParams son parámetros de DSN de otros drivers (mattn) que
// modernc no entiende; se eliminan para aceptar DSN heredados.
var unsupportedParams = []string{"_fk", "_foreign_keys", "cache"}

func init() {
	inner := &msqlite.Driver{}
	inner.MustRegisterDeterministicScalarFunction(FoldFunction, 1, foldSQL)
	inner.RegisterConnectionHook(enableForeignKeys)
	sql.Register(DriverName, &cleanDSNDriver{inner: inner})
}

// Fold normaliza s para comparar sin acentos ni mayúsculas: descompone (NFD),
// elimina las marcas diacríticas y pasa a minúsculas.
func Fold(s string) string {
	t := transform.Chain(norm.NFD, runes.Remove(runes.In(unicode.Mn)), norm.NFC)
	out, _, err := transform.String(t, s)
	if err != nil {
		out = s
	}
	return strings.ToLower(out)
}

func foldSQL(_ *msqlite.FunctionContext, args []driver.Value) (driver.Value, error) {
	switch v := args[0].(type) {
	case nil:
		return nil, nil
	case string:
		return Fold(v), nil
	case []byte:
		return Fold(string(v)), nil
	default:
		return Fold(fmt.Sprint(v)), nil
	}
}

// cleanDSNDriver envuelve el driver de modernc para aceptar DSN heredados.
type cleanDSNDriver struct {
	inner *msqlite.Driver
}

// Open abre una conexión con el DSN depurado.
func (d *cleanDSNDriver) Open(name string) (driver.Conn, error) {
	return d.inner.Open(CleanDSN(name))
}

// enableForeignKeys se ejecuta tras abrir cada conexión.
func enableForeignKeys(conn msqlite.ExecQuerierContext, _ string) error {
	_, err := conn.ExecContext(context.Background(), "PRAGMA foreign_keys = ON", nil)
	return err
}

// CleanDSN elimina parámetros no soportados por modernc, conservando el resto
// (incluidos los _pragma=...).
func CleanDSN(dsn string) string {
	path, query, found := strings.Cut(dsn, "?")
	if !found {
		return dsn
	}
	values, err := url.ParseQuery(query)
	if err != nil {
		return dsn
	}
	for _, p := range unsupportedParams {
		values.Del(p)
	}
	if len(values) == 0 {
		return path
	}
	return path + "?" + values.Encode()
}

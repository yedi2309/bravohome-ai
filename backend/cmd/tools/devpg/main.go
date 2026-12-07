// Command devpg arranca un PostgreSQL 16 local sin Docker ni permisos de
// administrador, para ejecutar los tests de integración en equipos donde no
// hay contenedores Linux (p. ej. Windows sin Docker Desktop).
//
// Es un módulo Go independiente para que su dependencia no entre en el binario
// de BravoHome. En CI se usa un service container de PostgreSQL en su lugar.
//
//	go run . -port 55432 -data <dir>
//	BRAVOHOME_TEST_POSTGRES_DSN=postgres://bravohome:bravohome-test@127.0.0.1:55432/bravohome?sslmode=disable
package main

import (
	"flag"
	"log"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"

	embeddedpostgres "github.com/fergusstrange/embedded-postgres"
)

func main() {
	port := flag.Uint("port", 55432, "puerto TCP en 127.0.0.1")
	data := flag.String("data", filepath.Join(os.TempDir(), "bravohome-devpg"), "directorio de trabajo")
	flag.Parse()

	pg := embeddedpostgres.NewDatabase(embeddedpostgres.DefaultConfig().
		Version(embeddedpostgres.V16).
		Port(uint32(*port)).
		Username("bravohome").
		Password("bravohome-test").
		Database("bravohome").
		Encoding("UTF8").
		Locale("C").
		RuntimePath(filepath.Join(*data, "runtime")).
		DataPath(filepath.Join(*data, "data")).
		BinariesPath(filepath.Join(*data, "bin")).
		CachePath(filepath.Join(*data, "cache")).
		Logger(os.Stderr))

	if err := pg.Start(); err != nil {
		log.Fatalf("devpg: %v", err)
	}
	log.Printf("devpg: READY postgres://bravohome:bravohome-test@127.0.0.1:%d/bravohome?sslmode=disable", *port)

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt, syscall.SIGTERM)
	<-stop
	if err := pg.Stop(); err != nil {
		log.Printf("devpg: stop: %v", err)
	}
}

// Command healthcheck comprueba que BravoHome responde en GET /api/v1/status.
//
// Existe para la imagen Dockerfile.hardened (distroless): no hay shell ni
// wget, así que el HEALTHCHECK ejecuta este binario estático. Sale con código
// 0 si el servidor responde 200 con title "BravoHome" en menos de 3 s, y con
// 1 en cualquier otro caso.
//
// Lee BRAVOHOME_WEB_PORT (7745 por defecto) y BRAVOHOME_WEB_HOST: si el
// servidor escucha en todas las interfaces se consulta 127.0.0.1.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"
)

const timeout = 3 * time.Second

func main() {
	if err := check(context.Background(), statusURL(os.Getenv), http.DefaultTransport); err != nil {
		fmt.Fprintln(os.Stderr, "healthcheck:", err)
		os.Exit(1)
	}
}

// statusURL construye la URL de estado a partir del entorno.
func statusURL(getenv func(string) string) string {
	port := 7745
	if p, err := strconv.Atoi(strings.TrimSpace(getenv("BRAVOHOME_WEB_PORT"))); err == nil && p > 0 && p < 65536 {
		port = p
	}
	host := strings.TrimSpace(getenv("BRAVOHOME_WEB_HOST"))
	switch {
	case host == "", strings.Contains(host, "://"), host == "0.0.0.0", host == "::", host == "[::]":
		host = "127.0.0.1"
	}
	return "http://" + net.JoinHostPort(strings.Trim(host, "[]"), strconv.Itoa(port)) + "/api/v1/status"
}

// check hace la petición con un plazo total de 3 s.
func check(ctx context.Context, url string, rt http.RoundTripper) error {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/json")
	client := &http.Client{
		Transport: rt,
		// Una redirección no es un estado sano.
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	res, err := client.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = res.Body.Close() }()
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("status %d", res.StatusCode)
	}
	var body struct {
		Title string `json:"title"`
	}
	if err := json.NewDecoder(io.LimitReader(res.Body, 64<<10)).Decode(&body); err != nil {
		return fmt.Errorf("decode status: %w", err)
	}
	if body.Title != "BravoHome" {
		return errors.New("unexpected title")
	}
	return nil
}

package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestStatusURL(t *testing.T) {
	cases := []struct {
		port, host, want string
	}{
		{"", "", "http://127.0.0.1:7745/api/v1/status"},
		{"8080", "", "http://127.0.0.1:8080/api/v1/status"},
		{"abc", "0.0.0.0", "http://127.0.0.1:7745/api/v1/status"},
		{"70000", "::", "http://127.0.0.1:7745/api/v1/status"},
		{"7745", "unix:///run/bh.sock", "http://127.0.0.1:7745/api/v1/status"},
		{"7745", "10.0.0.2", "http://10.0.0.2:7745/api/v1/status"},
		{"7745", "[::1]", "http://[::1]:7745/api/v1/status"},
	}
	for _, c := range cases {
		env := map[string]string{"BRAVOHOME_WEB_PORT": c.port, "BRAVOHOME_WEB_HOST": c.host}
		if got := statusURL(func(k string) string { return env[k] }); got != c.want {
			t.Errorf("statusURL(%q, %q) = %q, want %q", c.port, c.host, got, c.want)
		}
	}
}

func TestCheck(t *testing.T) {
	cases := []struct {
		name    string
		handler http.HandlerFunc
		ok      bool
	}{
		{"sano", func(w http.ResponseWriter, _ *http.Request) {
			_, _ = w.Write([]byte(`{"title":"BravoHome","demo":false}`))
		}, true},
		{"500", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusInternalServerError) }, false},
		{"otro servicio", func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte(`{"title":"Other"}`)) }, false},
		{"no JSON", func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte(`<html>`)) }, false},
		{"redirección", func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, "/login", http.StatusFound) }, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			// Arrange
			srv := httptest.NewServer(c.handler)
			defer srv.Close()
			// Act
			err := check(context.Background(), srv.URL+"/api/v1/status", http.DefaultTransport)
			// Assert
			if (err == nil) != c.ok {
				t.Fatalf("check() error = %v, want ok=%v", err, c.ok)
			}
		})
	}
}

func TestCheckTimeout(t *testing.T) {
	block := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { <-block }))
	defer srv.Close()
	defer close(block)
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	start := time.Now()
	if err := check(ctx, srv.URL, http.DefaultTransport); err == nil {
		t.Fatal("check() = nil, want timeout error")
	}
	if time.Since(start) > timeout {
		t.Fatal("check() did not honour the deadline")
	}
}

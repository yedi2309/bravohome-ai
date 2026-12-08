package mid

import (
	"net/http"
	"sync"
	"time"

	"github.com/go-chi/chi/v5/middleware"

	"github.com/yedi2309/bravohome-ai/backend/internal/adapters/inbound/http/web"
)

// maxLimiterKeys acota la memoria de los limitadores; al superarlo se
// eliminan las entradas inactivas y, si no basta, todas (fail-open
// controlado frente a un agotamiento de memoria con IPs falsas).
const maxLimiterKeys = 100_000

// FailureLimiterConfig configura authLimiter (BRAVOHOME_AUTH_RATE_LIMIT_*).
type FailureLimiterConfig struct {
	Enabled     bool
	Window      time.Duration
	MaxAttempts int
	BaseBackoff time.Duration
	MaxBackoff  time.Duration
	Now         func() time.Time
}

type failureEntry struct {
	failures     []time.Time
	strikes      int
	blockedUntil time.Time
	lastSeen     time.Time
}

// FailureLimiter es authLimiter: cuenta respuestas fallidas (4xx salvo 429)
// por IP|ruta. Al llegar a MaxAttempts fallos dentro de Window bloquea la
// clave con backoff exponencial (Base, 2·Base, 4·Base... hasta Max) y
// responde 429 con Retry-After (MITRE T1110). Un éxito reinicia la clave.
type FailureLimiter struct {
	cfg FailureLimiterConfig
	mu  sync.Mutex
	m   map[string]*failureEntry
}

// NewFailureLimiter crea el limitador.
func NewFailureLimiter(cfg FailureLimiterConfig) *FailureLimiter {
	if cfg.Now == nil {
		cfg.Now = time.Now
	}
	return &FailureLimiter{cfg: cfg, m: make(map[string]*failureEntry)}
}

// Handler aplica el limitador.
func (l *FailureLimiter) Handler(next http.Handler) http.Handler {
	if !l.cfg.Enabled {
		return next
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		key := ClientIP(r) + "|" + r.URL.Path
		if wait := l.blocked(key); wait > 0 {
			web.Error(w, r, web.TooManyRequests(wait))
			return
		}
		ww := middleware.NewWrapResponseWriter(w, r.ProtoMajor)
		next.ServeHTTP(ww, r)
		status := ww.Status()
		switch {
		case status >= 400 && status < 500 && status != http.StatusTooManyRequests:
			l.fail(key)
		case status > 0 && status < 400:
			l.reset(key)
		}
	})
}

func (l *FailureLimiter) blocked(key string) time.Duration {
	l.mu.Lock()
	defer l.mu.Unlock()
	e, ok := l.m[key]
	if !ok {
		return 0
	}
	if now := l.cfg.Now(); now.Before(e.blockedUntil) {
		return e.blockedUntil.Sub(now)
	}
	return 0
}

func (l *FailureLimiter) fail(key string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.cfg.Now()
	l.gc(now)
	e, ok := l.m[key]
	if !ok {
		e = &failureEntry{}
		l.m[key] = e
	}
	e.lastSeen = now
	kept := e.failures[:0]
	for _, t := range e.failures {
		if now.Sub(t) < l.cfg.Window {
			kept = append(kept, t)
		}
	}
	e.failures = append(kept, now)
	if len(e.failures) >= l.cfg.MaxAttempts {
		e.strikes++
		backoff := l.cfg.BaseBackoff
		for i := 1; i < e.strikes && backoff < l.cfg.MaxBackoff; i++ {
			backoff *= 2
		}
		backoff = min(backoff, l.cfg.MaxBackoff)
		e.blockedUntil = now.Add(backoff)
		e.failures = e.failures[:0]
	}
}

func (l *FailureLimiter) reset(key string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	delete(l.m, key)
}

// gc elimina las claves inactivas cuando el mapa crece demasiado.
func (l *FailureLimiter) gc(now time.Time) {
	if len(l.m) < maxLimiterKeys {
		return
	}
	idle := l.cfg.Window + l.cfg.MaxBackoff
	for k, e := range l.m {
		if now.Sub(e.lastSeen) > idle && now.After(e.blockedUntil) {
			delete(l.m, k)
		}
	}
	if len(l.m) >= maxLimiterKeys {
		clear(l.m)
	}
}

// RateLimiter es un limitador de ventana fija por IP (registerLimiter: 5/min;
// notifierTestLimiter: 10/min).
type RateLimiter struct {
	limit  int
	window time.Duration
	now    func() time.Time
	mu     sync.Mutex
	m      map[string]*windowEntry
}

type windowEntry struct {
	start time.Time
	count int
}

// NewRateLimiter crea un limitador de limit peticiones por window.
func NewRateLimiter(limit int, window time.Duration, now func() time.Time) *RateLimiter {
	if now == nil {
		now = time.Now
	}
	return &RateLimiter{limit: limit, window: window, now: now, m: make(map[string]*windowEntry)}
}

// Handler aplica el limitador.
func (l *RateLimiter) Handler(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if wait := l.take(ClientIP(r)); wait > 0 {
			web.Error(w, r, web.TooManyRequests(wait))
			return
		}
		next.ServeHTTP(w, r)
	})
}

// HandlerBy aplica el limitador con la clave que devuelve key (p. ej. el
// usuario autenticado, para el límite de IA por usuario). Una clave vacía
// usa la IP.
func (l *RateLimiter) HandlerBy(key func(*http.Request) string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			k := key(r)
			if k == "" {
				k = "ip:" + ClientIP(r)
			}
			if wait := l.take(k); wait > 0 {
				web.Error(w, r, web.TooManyRequests(wait))
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

// UserKey es la clave por usuario de HandlerBy (requiere mwTenant antes).
func UserKey(r *http.Request) string {
	if a, ok := web.ActorFrom(r.Context()); ok {
		return "user:" + a.UserID.String()
	}
	return ""
}

func (l *RateLimiter) take(key string) time.Duration {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	if len(l.m) >= maxLimiterKeys {
		for k, e := range l.m {
			if now.Sub(e.start) >= l.window {
				delete(l.m, k)
			}
		}
		if len(l.m) >= maxLimiterKeys {
			clear(l.m)
		}
	}
	e, ok := l.m[key]
	if !ok || now.Sub(e.start) >= l.window {
		l.m[key] = &windowEntry{start: now, count: 1}
		return 0
	}
	if e.count >= l.limit {
		return e.start.Add(l.window).Sub(now)
	}
	e.count++
	return 0
}

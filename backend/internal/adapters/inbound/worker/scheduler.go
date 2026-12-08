package worker

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/rs/zerolog"

	"github.com/yedi2309/bravohome-ai/backend/internal/application/ports/in"
)

// Task es una tarea recurrente.
type Task struct {
	Name string
	// Every es el intervalo entre ejecuciones.
	Every time.Duration
	// OnTheHour alinea las ejecuciones al inicio de cada hora local (el
	// envío de notificaciones evalúa si son las 08:00).
	OnTheHour bool
	// AtStart ejecuta la tarea también al arrancar.
	AtStart bool
	Run     func(ctx context.Context, now time.Time) (int, error)
}

// Scheduler ejecuta tareas recurrentes hasta que su contexto termina.
type Scheduler struct {
	tasks []Task
	now   func() time.Time
	log   zerolog.Logger
}

// NewScheduler crea un scheduler. now devuelve la hora local.
func NewScheduler(log zerolog.Logger, now func() time.Time, tasks ...Task) *Scheduler {
	if now == nil {
		now = time.Now
	}
	return &Scheduler{tasks: tasks, now: now, log: log}
}

// DefaultTasks son las tareas de la sección 4.4: purgas cada 24 h (y al
// arrancar) y notificaciones de mantenimiento evaluadas cada hora en punto.
func DefaultTasks(h in.HousekeepingUseCase, m in.MaintenanceUseCase) []Task {
	daily := func(name string, fn func(context.Context, time.Time) (int, error)) Task {
		return Task{Name: name, Every: 24 * time.Hour, AtStart: true, Run: fn}
	}
	return []Task{
		daily("purge-tokens", h.PurgeExpiredTokens),
		daily("purge-password-reset-tokens", h.PurgeExpiredResets),
		daily("purge-invitations", h.PurgeExpiredInvitations),
		daily("purge-stale-exports", h.PurgeStaleExports),
		{Name: "send-notifications", Every: time.Hour, OnTheHour: true, Run: m.SendDueNotifications},
	}
}

// NextRun calcula la siguiente ejecución tras now.
func NextRun(t Task, now time.Time) time.Time {
	if t.OnTheHour {
		y, mo, d := now.Date()
		return time.Date(y, mo, d, now.Hour()+1, 0, 0, 0, now.Location())
	}
	return now.Add(t.Every)
}

// Run lanza una goroutine por tarea y espera a que todas terminen.
func (s *Scheduler) Run(ctx context.Context) {
	var wg sync.WaitGroup
	for _, t := range s.tasks {
		wg.Go(func() { s.loop(ctx, t) })
	}
	wg.Wait()
}

func (s *Scheduler) loop(ctx context.Context, t Task) {
	if t.AtStart {
		s.execute(ctx, t)
	}
	for {
		wait := NextRun(t, s.now()).Sub(s.now())
		timer := time.NewTimer(max(wait, time.Second))
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case <-timer.C:
			s.execute(ctx, t)
		}
	}
}

// execute ejecuta la tarea recuperando pánicos.
func (s *Scheduler) execute(ctx context.Context, t Task) {
	log := s.log.With().Str("task", t.Name).Logger()
	defer func() {
		if r := recover(); r != nil {
			log.Error().Err(fmt.Errorf("panic: %v", r)).Msg("task failed")
		}
	}()
	n, err := t.Run(ctx, s.now())
	if err != nil {
		log.Error().Err(err).Int("affected", n).Msg("task failed")
		return
	}
	if n > 0 {
		log.Info().Int("affected", n).Msg("task done")
	}
}

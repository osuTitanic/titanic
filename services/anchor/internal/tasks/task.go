package tasks

import (
	"log/slog"
	"time"

	"github.com/osuTitanic/titanic/internal/scheduler"
	"github.com/osuTitanic/titanic/services/anchor/internal/server"
)

type Task func(ctx *server.AppContext, logger *slog.Logger) error

// Dispatch starts the background tasks
func Dispatch(ctx *server.AppContext) *scheduler.Scheduler {
	s := scheduler.New()

	// TODO: Add event listener task
	// TODO: Add multiplayer lobby cleanup task

	s.Add(scheduler.Every(12*time.Second), dispatcher(Ping, ctx)).SetLogger("tasks/ping")
	s.Add(scheduler.Every(8*time.Second), dispatcher(UpdateChannels, ctx)).SetLogger("tasks/channels")
	s.Start()
	return s
}

func dispatcher(task Task, ctx *server.AppContext) func(logger *slog.Logger) error {
	return func(logger *slog.Logger) error {
		start := time.Now()
		err := task(ctx, logger)

		logger.Debug(
			"Task finished",
			"took", time.Since(start),
			"error", err,
		)
		return err
	}
}

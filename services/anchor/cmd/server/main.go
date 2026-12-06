package main

import (
	"log/slog"
	"os"

	"github.com/osuTitanic/titanic/services/anchor/internal/clients/osu"
	"github.com/osuTitanic/titanic/services/anchor/internal/server"

	"github.com/osuTitanic/titanic/internal/logging"
	"github.com/osuTitanic/titanic/internal/state"
)

func main() {
	logging.SetDefault("titanic", slog.LevelDebug)

	app, err := state.NewState(".env")
	if err != nil {
		slog.Error("Failed to initialize application", "error", err)
		os.Exit(1)
	}
	defer app.Close()

	osuTcp := server.NewTcpServer(
		"OsuTcpServer", osu.HandleConnection,
		func() *state.State { return app }, // TODO: Add context struct that also contains services (chat, multi, spec, ...)
	)
	err = osuTcp.Serve(":13380")
	// TODO: serve on other ports

	if err != nil {
		slog.Error("Failed to start server", "err", err)
		os.Exit(1)
	}
}

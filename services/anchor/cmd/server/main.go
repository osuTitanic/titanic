package main

import (
	"log/slog"
	"os"

	"github.com/osuTitanic/titanic/services/anchor/internal/clients/osu"
	"github.com/osuTitanic/titanic/services/anchor/internal/server"

	"github.com/osuTitanic/titanic/internal/logging"
)

func main() {
	logging.SetDefault("titanic", slog.LevelDebug)

	osuTcp := server.NewTcpServer("OsuTcpServer", osu.HandleConnection)
	err := osuTcp.Serve(":13382")
	// TODO: serve on other ports

	if err != nil {
		slog.Error("Failed to start server", "err", err)
		os.Exit(1)
	}
}

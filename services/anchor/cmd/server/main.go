package main

import (
	"fmt"
	"log/slog"
	"os"

	"github.com/osuTitanic/titanic/services/anchor/internal/clients/osu"
	"github.com/osuTitanic/titanic/services/anchor/internal/server"
	"github.com/osuTitanic/titanic/services/anchor/internal/tasks"

	"github.com/osuTitanic/titanic/internal/healthchecks"
	"github.com/osuTitanic/titanic/internal/logging"
	"github.com/osuTitanic/titanic/internal/state"

	"golang.org/x/sync/errgroup"
)

func main() {
	// Run a healthcheck if passed as an argument, e.g. for docker
	if len(os.Args) > 1 && os.Args[1] == "healthcheck" {
		os.Exit(healthchecks.RunHttp(os.Args[2:]))
	}

	logging.SetDefault("titanic", slog.LevelDebug)

	app, err := state.NewState(".env")
	if err != nil {
		slog.Error("Failed to initialize application", "error", err)
		os.Exit(1)
	}
	defer app.Close()

	slog.Info("Running anchor!", "domain", app.Config.DomainName)
	// TODO: Display more runtime info in startup log

	appContext := initializeComponents(app)
	if appContext == nil {
		os.Exit(1)
	}
	defer appContext.Close()

	taskScheduler := tasks.Dispatch(appContext)
	defer taskScheduler.Stop()

	contextFactory := func() *server.Context {
		return &server.Context{AppContext: appContext}
	}
	osuTcp := server.NewTcpServer(
		"OsuTcpServer",
		osu.HandleStreamingConnection,
		contextFactory,
	)
	osuHttp := server.NewHttpServer(
		"OsuHttpServer",
		osu.HandlePollingConnection,
		contextFactory,
	)
	wg := new(errgroup.Group)

	for _, port := range app.Config.BanchoTcpPorts {
		wg.Go(func() error {
			bind := fmt.Sprintf(":%d", port)
			return osuTcp.Serve(bind)
		})
	}

	wg.Go(func() error {
		bind := fmt.Sprintf(":%d", app.Config.BanchoHttpPort)
		return osuHttp.Serve(bind)
	})

	if err := wg.Wait(); err != nil {
		slog.Error("Failed to start server", "err", err)
		os.Exit(1)
	}
}

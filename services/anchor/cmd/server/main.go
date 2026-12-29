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

	bot, err := initializeBanchoBot(app)
	if err != nil {
		// BanchoBot is an essential part of the bancho server and
		// will be used throughout it a lot. We don't want it to be missing.
		slog.Error("Failed to initialize banchobot", "error", err)
		os.Exit(1)
	}

	chat, err := initializeChatService(app, bot)
	if err != nil {
		// TODO: Not sure if we'd want to continue here, but the
		// 		 service would (technically) work without channels.
		slog.Warn("Failed to initialize channels", "error", err)
	}
	defer chat.Close()

	logins := initializeLoginBatcher(app)
	defer logins.Close()

	players := initializePlayerService()
	players.Add(bot)

	appContext := &server.AppContext{
		State:   app,
		Bot:     bot,
		Chat:    chat,
		Players: players,
		Logins:  logins,
	}
	contextFactory := func() *server.Context {
		return &server.Context{AppContext: appContext}
	}

	taskScheduler := tasks.Dispatch(appContext)
	defer taskScheduler.Stop()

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

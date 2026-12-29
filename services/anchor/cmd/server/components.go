package main

import (
	"log/slog"
	"time"

	"github.com/osuTitanic/titanic/internal/batcher"
	"github.com/osuTitanic/titanic/internal/schemas"
	"github.com/osuTitanic/titanic/internal/state"
	"github.com/osuTitanic/titanic/services/anchor/internal/bot"
	"github.com/osuTitanic/titanic/services/anchor/internal/chat"
	"github.com/osuTitanic/titanic/services/anchor/internal/players"
	"github.com/osuTitanic/titanic/services/anchor/internal/server"
)

func initializeComponents(app *state.State) *server.AppContext {
	players := players.NewPlayerService()
	chat := chat.NewChatService()

	bot, err := bot.NewBanchoBot(1, app, chat, players)
	if err != nil {
		// BanchoBot is an essential part of the bancho server and
		// will be used throughout it a lot. We don't want it to be missing.
		slog.Error("Failed to initialize banchobot", "error", err)
		return nil
	}
	players.Add(bot)

	if err := chat.Setup(app, bot, players); err != nil {
		// Service is technically able to continue without channels
		slog.Warn("Failed to initialize channels", "error", err)
	}

	// Batcher to write login entries to the database in batches async
	logins := batcher.New(app.Logins.CreateMany, app.Logins.Create, batcher.Options[*schemas.Login]{
		Name:          "Logins",
		MaxBatch:      100,
		WriteInterval: 250 * time.Millisecond,
		BufferSize:    4096,
	})

	return &server.AppContext{
		State:   app,
		Bot:     bot,
		Chat:    chat,
		Players: players,
		Logins:  logins,
	}
}

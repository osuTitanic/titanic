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
	var err error
	var bot *bot.BanchoBot
	var chat *chat.ChatService
	var players *players.PlayerService

	logins := initializeLoginBatcher(app)
	players = initializePlayerService()

	bot, err = initializeBanchoBot(app, chat, players)
	if err != nil {
		// BanchoBot is an essential part of the bancho server and
		// will be used throughout it a lot. We don't want it to be missing.
		slog.Error("Failed to initialize banchobot", "error", err)
		return nil
	}

	chat, err = initializeChatService(app, bot, players)
	if err != nil {
		// Service is technically able to continue without channels
		slog.Warn("Failed to initialize channels", "error", err)
	}

	return &server.AppContext{
		State:   app,
		Bot:     bot,
		Chat:    chat,
		Players: players,
		Logins:  logins,
	}
}

func initializePlayerService() *players.PlayerService {
	return players.NewPlayerService()
}

func initializeChatService(app *state.State, bot *bot.BanchoBot, players *players.PlayerService) (*chat.ChatService, error) {
	chat := chat.NewChatService()
	err := chat.Setup(app, bot, players)
	return chat, err
}

func initializeBanchoBot(app *state.State, chat *chat.ChatService, players *players.PlayerService) (*bot.BanchoBot, error) {
	bot, err := bot.NewBanchoBot(1, app, chat, players)
	if err != nil {
		return nil, err
	}
	players.Add(bot)
	return bot, nil
}

func initializeLoginBatcher(app *state.State) *batcher.Batcher[*schemas.Login] {
	return batcher.New(app.Logins.CreateMany, app.Logins.Create, batcher.Options[*schemas.Login]{
		Name:          "Logins",
		MaxBatch:      100,
		WriteInterval: 250 * time.Millisecond,
		BufferSize:    4096,
	})
}

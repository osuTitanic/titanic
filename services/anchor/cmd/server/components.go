package main

import (
	"time"

	"github.com/osuTitanic/titanic/internal/batcher"
	"github.com/osuTitanic/titanic/internal/schemas"
	"github.com/osuTitanic/titanic/internal/state"
	"github.com/osuTitanic/titanic/services/anchor/internal/bot"
	"github.com/osuTitanic/titanic/services/anchor/internal/chat"
	"github.com/osuTitanic/titanic/services/anchor/internal/clients/bancho"
	"github.com/osuTitanic/titanic/services/anchor/internal/players"
)

func initializeChatService(app *state.State, bot bancho.Client) (*chat.ChatService, error) {
	chat := chat.NewChatService()
	err := chat.Setup(app, bot)
	return chat, err
}

func initializePlayerService() *players.PlayerService {
	return players.NewPlayerService()
}

func initializeBanchoBot(app *state.State) (bancho.Client, error) {
	return bot.NewBanchoBot(1, app)
}

func initializeLoginBatcher(app *state.State) *batcher.Batcher[*schemas.Login] {
	return batcher.New(app.Logins.CreateMany, app.Logins.Create, batcher.Options[*schemas.Login]{
		Name:          "Logins",
		MaxBatch:      100,
		WriteInterval: 250 * time.Millisecond,
		BufferSize:    4096,
	})
}

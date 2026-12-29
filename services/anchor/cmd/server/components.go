package main

import (
	"errors"
	"log/slog"
	"time"

	"github.com/osuTitanic/titanic/internal/batcher"
	"github.com/osuTitanic/titanic/internal/schemas"
	"github.com/osuTitanic/titanic/internal/state"
	"github.com/osuTitanic/titanic/services/anchor/internal/chat"
	"github.com/osuTitanic/titanic/services/anchor/internal/clients/bancho"
	"github.com/osuTitanic/titanic/services/anchor/internal/players"
)

func initializeBanchoBot(app *state.State) (bancho.Client, error) {
	banchoBotUser, err := app.Users.ById(
		1,
		"Stats",
		"Groups",
		"Groups.Group",
		"Relationships",
		"TargetRelationships",
	)
	if err != nil {
		return nil, err
	}

	banchoBot := &bancho.ClientBase{Identifier: "127.0.0.1"}
	banchoBot.SetUser(banchoBotUser, banchoBotUser.PreferredMode)
	banchoBot.ReloadRankings(app.Rankings)
	banchoBot.UpdateGeolocation(false, app.Location)
	return banchoBot, nil
}

func initializeChatService(app *state.State, bot bancho.Client) (*chat.ChatService, error) {
	if bot == nil {
		return nil, errors.New("banchobot is not initialized")
	}

	chat := chat.NewChatService()
	err := chat.Setup(app, bot)
	return chat, err
}

func initializePlayerService() *players.PlayerService {
	return players.NewPlayerService() // yea, thats basically it
}

func initializeLoginBatcher(app *state.State) *batcher.Batcher[*schemas.Login] {
	logger := slog.Default().With("component", "batcher/logins")

	return batcher.New(app.Logins.CreateMany, batcher.Options[*schemas.Login]{
		Name:          "logins",
		MaxBatch:      100,
		WriteInterval: 250 * time.Millisecond,
		BufferSize:    4096,
		Logger:        logger,
		OnError: func(batch []*schemas.Login, err error) {
			logger.Warn(
				"Batch insert failed, falling back to single inserts",
				"count", len(batch), "error", err,
			)
			for _, login := range batch {
				if err := app.Logins.Create(login); err != nil {
					logger.Warn("Failed to store login", "userId", login.UserId, "error", err)
				}
			}
		},
	})
}

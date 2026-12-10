package main

import (
	"errors"

	"github.com/osuTitanic/titanic/internal/state"
	"github.com/osuTitanic/titanic/services/anchor/internal/chat"
	"github.com/osuTitanic/titanic/services/anchor/internal/clients/bancho"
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

	banchoBot := &bancho.ClientBase{}
	banchoBot.ApplyUser(banchoBotUser, banchoBotUser.PreferredMode)
	return banchoBot, nil
}

func initializeChatService(app *state.State, bot bancho.Client) (*chat.ChatService, error) {
	if bot == nil {
		return nil, errors.New("banchobot is not initialized")
	}
	chat := chat.NewChatService()

	channels, err := app.Channels.All()
	if err != nil {
		return nil, err
	}
	for _, channel := range channels {
		chat.CreateChannel(channel, bot)
	}
	return chat, nil
}

package main

import (
	"errors"
	"slices"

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

	channels, err := app.Channels.All()
	if err != nil {
		return nil, err
	}
	for _, channel := range channels {
		instance, ok := chat.CreateChannel(channel, bot)
		if !ok {
			app.Logger.Warn("Failed to create channel", "name", channel.Name)
			continue
		}
		// Channels like #osu & #announce should be automatically joined upon login
		instance.SetAutojoin(slices.Contains(app.Config.AutojoinChannels, instance.Name()))
	}

	// Let BanchoBot join all channels
	for channel := range chat.GetChannels() {
		channel.Add(bot)
	}
	return chat, nil
}

func initializePlayerService() *players.PlayerService {
	return players.NewPlayerService() // yea, thats basically it
}

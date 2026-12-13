package osu

import (
	"slices"

	"github.com/Lekuruu/chio-go"
	"github.com/osuTitanic/titanic/services/anchor/internal/server"
)

var clientChannels = []string{
	"#userlog",
	"#highlight",
}

func HandleChannelJoin(ctx *server.Context, client *OsuClient, channelName string) error {
	if slices.Contains(clientChannels, channelName) {
		channel := newLocalChannel(channelName)
		return client.DeliverChannelJoined(channel)
	}

	// TODO: Resolve #multiplayer & #spectator channels a bit differently
	// TODO: Move client feedback to channel.Add(...)

	channel := ctx.Chat.GetChannel(channelName)
	if channel == nil {
		return client.DeliverChannelRevoked(channelName)
	}
	if !channel.Add(client) {
		return client.DeliverChannelRevoked(channelName)
	}
	return client.DeliverChannelJoined(channel)
}

func init() {
	RegisterHandler(chio.OsuChannelJoin, HandleChannelJoin)
}

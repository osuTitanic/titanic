package tasks

import (
	"log/slog"

	"github.com/osuTitanic/titanic/services/anchor/internal/chat"
	"github.com/osuTitanic/titanic/services/anchor/internal/clients/bancho"
	"github.com/osuTitanic/titanic/services/anchor/internal/clients/capabilities"
	"github.com/osuTitanic/titanic/services/anchor/internal/server"
)

// osu! clients need updates to the channel user counts when a player joins / leaves.
// Sending that packet directly after the user left or joined is expensive, so we
// queue that update to be processed by this background task.

type ChannelTarget interface {
	bancho.Client
	capabilities.Channels
}

func UpdateChannels(ctx *server.AppContext, logger *slog.Logger) error {
	var pendingChannels []*chat.Channel

	// Collect all channels that need an update
	for _, channel := range ctx.Chat.GetChannels() {
		if !channel.Public() {
			continue
		}
		if channel.ConsumeUpdate() {
			pendingChannels = append(pendingChannels, channel)
		}
	}

	if len(pendingChannels) == 0 {
		return nil
	}

	// Send the update out to all clients who need it
	for _, client := range ctx.Players.With[ChannelTarget]() {
		for _, channel := range pendingChannels {
			if !channel.CanRead(client) {
				continue
			}
			client.DeliverChannelUpdate(channel)
		}
	}
	return nil
}

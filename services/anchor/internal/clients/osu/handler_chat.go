package osu

import (
	"fmt"
	"slices"
	"strings"

	"github.com/Lekuruu/chio-go"
	"github.com/osuTitanic/titanic/services/anchor/internal/models"
	"github.com/osuTitanic/titanic/services/anchor/internal/server"
)

var clientChannels = []string{
	"#userlog",
	"#highlight",
}

func handleChannelJoin(ctx *server.Context, client *OsuClient, channelName string) error {
	if slices.Contains(clientChannels, channelName) {
		channel := newLocalChannel(channelName)
		return client.DeliverChannelJoined(channel)
	}

	channel := client.resolveChannel(channelName, ctx.Chat)
	if channel == nil {
		return client.DeliverChannelRevoked(channelName)
	}

	channel.Add(client)
	return nil
}

func handleChannelLeave(ctx *server.Context, client *OsuClient, channelName string) error {
	channel := client.resolveChannel(channelName, ctx.Chat)
	if channel == nil {
		return client.DeliverChannelRevoked(channelName)
	}
	channel.Remove(client, false)
	return nil
}

func handleSendMessage(ctx *server.Context, client *OsuClient, message models.Message) error {
	if slices.Contains(clientChannels, message.Target()) {
		return nil
	}

	channel := client.resolveChannel(message.Target(), ctx.Chat)
	if channel == nil {
		return client.DeliverChannelRevoked(message.Target())
	}

	content := message.Content()
	if strings.HasPrefix(content, "/me") {
		content = strings.TrimLeft(content, "/me")
		content = fmt.Sprintf("\x01ACTION%s\x01", content)
	}

	channel.SendMessage(client, content)
	return nil
}

func handleSendMessagePrivate(ctx *server.Context, client *OsuClient, message models.Message) error {
	ctx.Chat.HandlePrivateMessage(client, message, ctx.Players)
	return nil
}

func handleAwayMessage(_ *server.Context, client *OsuClient, message models.Message) error {
	client.SetAwayMessage(message.Content())
	// TODO: Send BanchoBot messages
	// 		 "You have been marked as being away: <message>"
	// 		 "You are no longer marked as being away"

	// TODO: Add way of tracking who we sent the away message to
	return nil
}

func init() {
	RegisterHandler(chio.OsuChannelJoin, handleChannelJoin)
	RegisterHandler(chio.OsuChannelLeave, handleChannelLeave)
	RegisterHandler(chio.OsuSendIrcMessage, handleSendMessage)
	RegisterHandler(chio.OsuSendIrcMessagePrivate, handleSendMessagePrivate)
	RegisterHandler(chio.OsuSetIrcAwayMessage, handleAwayMessage)
}

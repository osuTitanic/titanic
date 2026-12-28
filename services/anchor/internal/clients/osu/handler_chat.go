package osu

import (
	"fmt"
	"slices"
	"strings"

	"github.com/Lekuruu/chio-go"
	"github.com/osuTitanic/titanic/internal/discord"
)

var clientChannels = []string{
	"#userlog",
	"#highlight",
}

func handleChannelJoin(client *OsuClient, channelName string) error {
	if slices.Contains(clientChannels, channelName) {
		channel := newLocalChannel(channelName)
		return client.DeliverChannelJoined(channel)
	}

	channel := client.resolveChannel(channelName, client.app.Chat)
	if channel == nil {
		return client.DeliverChannelRevoked(channelName)
	}

	channel.Add(client)
	return nil
}

func handleChannelLeave(client *OsuClient, channelName string) error {
	channel := client.resolveChannel(channelName, client.app.Chat)
	if channel == nil {
		return client.DeliverChannelRevoked(channelName)
	}
	channel.Remove(client, false)
	return nil
}

func handleSendMessage(client *OsuClient, message chio.Message) error {
	if slices.Contains(clientChannels, message.Target()) {
		return nil
	}

	channel := client.resolveChannel(message.Target(), client.app.Chat)
	if channel == nil {
		return client.DeliverChannelRevoked(message.Target())
	}

	content := message.Content()
	if strings.HasPrefix(content, "/me") {
		content = strings.TrimLeft(content, "/me")
		content = fmt.Sprintf("\x01ACTION%s\x01", content)
	}

	channel.SendMessage(client, content, client.app.State)
	return nil
}

func handleSendMessagePrivate(client *OsuClient, message chio.Message) error {
	if message.Target() == "peppy" {
		// This could be an internal osu! anti-cheat message
		err := client.app.State.Officer.Call(
			discord.OfficerTagModeration,
			fmt.Sprintf("%s tried to message peppy: %q", client.Name(), message.Content()),
		)
		if err != nil {
			client.Logger.Warn("Failed to notify officer", "error", err)
		}
		return nil
	}

	// Target user may have multiple clients that we need to send the message to
	targets := client.app.Players.ByName(message.Target())

	client.app.Chat.HandlePrivateMessage(
		client,
		client.app.State,
		message.Content(),
		slices.Collect(targets)...,
	)
	return nil
}

func handleAwayMessage(client *OsuClient, message chio.Message) error {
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

package osu

import (
	"strings"

	"github.com/osuTitanic/titanic/internal/state"
	"github.com/osuTitanic/titanic/services/anchor/internal/chat"
	"github.com/osuTitanic/titanic/services/anchor/internal/clients/bancho"
	"github.com/osuTitanic/titanic/services/anchor/internal/models"
)

//
// VERY HACKY SHIT INCOMING!!! BEWARE!!
//

// so basically, osu! clients need #multi_<id> and #spec_<id> translated
// to #multiplayer and #spectator accordingly. this is what we're doing here.
// it is not very pretty...

type mutableChannel interface {
	models.Channel

	Add(bancho.Client) bool
	Remove(bancho.Client, bool) bool
	SendMessage(bancho.Client, string, *state.State)
}

type resolvedChannel struct {
	models.Channel
	name string
}

func (channel resolvedChannel) Name() string {
	return channel.name
}

type resolvedMessage struct {
	models.Message
	target string
}

func (message resolvedMessage) Target() string {
	return message.target
}

// Translate to correct channel name for models.Channel

func (client *OsuClient) resolveChannelInfo(channel models.Channel) models.Channel {
	return resolvedChannel{
		Channel: channel,
		name:    client.resolveChannelName(channel.Name()),
	}
}

// Translate to correct channel name for models.Message

func (client *OsuClient) resolveChannelMessage(message models.Message) models.Message {
	return resolvedMessage{
		Message: message,
		target:  client.resolveChannelName(message.Target()),
	}
}

// Resolve the correct channel for incoming client packets

func (client *OsuClient) resolveChannel(name string, cs *chat.ChatService) mutableChannel {
	if name == "#spectator" {
		var hostId int32

		if spectating := client.Spectating; spectating != nil {
			// User is spectating someone else
			hostId = spectating.Id()
		} else {
			// User is being spectated
			hostId = client.Id()
		}

		if ch := cs.GetSpectatorChannel(hostId); ch != nil {
			return ch
		}
		return nil
	}

	if name == "#multiplayer" {
		// TODO: Resolve to target multiplayer match channel
	}

	// Regular channel
	if ch := cs.GetChannel(name); ch != nil {
		return ch
	}
	return nil
}

func (client *OsuClient) resolveChannelName(name string) string {
	if strings.HasPrefix(name, "#spec_") {
		return "#spectator"
	}
	if strings.HasPrefix(name, "#multi_") {
		return "#multiplayer"
	}
	return name
}

package chat

import (
	"iter"
	"log/slog"
	"maps"

	"github.com/osuTitanic/titanic/internal/schemas"
	"github.com/osuTitanic/titanic/services/anchor/internal/clients/bancho"
	"github.com/osuTitanic/titanic/services/anchor/internal/clients/capabilities"
	"github.com/osuTitanic/titanic/services/anchor/internal/models"
	"github.com/osuTitanic/titanic/services/anchor/internal/players"
)

type ChatService struct {
	channels map[string]*Channel
	logger   *slog.Logger
}

func NewChatService() *ChatService {
	return &ChatService{
		channels: make(map[string]*Channel),
		logger:   slog.Default().With("component", "ChatService"),
	}
}

func (service *ChatService) CreateChannel(schema *schemas.Channel, owner models.UserInfo) (*Channel, bool) {
	if _, exists := service.channels[schema.Name]; exists {
		return nil, false
	}

	channel := NewChannel(schema, owner)
	if success := service.RegisterChannel(channel); !success {
		return nil, false
	}

	// TODO: deliver channel available to all users
	return channel, true
}

func (service *ChatService) RegisterChannel(channel *Channel) bool {
	if _, exists := service.channels[channel.name]; exists {
		return false
	}
	service.channels[channel.name] = channel
	service.logger.Info("Channel registered", "name", channel.name)
	return true
}

func (service *ChatService) GetChannel(name string) *Channel {
	return service.channels[name]
}

func (service *ChatService) GetChannels() iter.Seq[*Channel] {
	return maps.Values(service.channels)
}

func (service *ChatService) RemoveChannel(name string) bool {
	if _, exists := service.channels[name]; !exists {
		return false
	}
	// TODO: deliver channel revoked to all users in that channel
	delete(service.channels, name)
	return true
}

func (service *ChatService) RemoveClient(client bancho.Client) {
	for channel := range service.GetChannels() {
		channel.Remove(client, true)
	}
}

func (service *ChatService) HandlePrivateMessage(sender bancho.Client, message models.Message, ps *players.PlayerService) {
	/*
	 * TODO:
	 * - Check if target is "peppy" (anti-cheat message)
	 * - Check if target has blocked sender and vice versa
	 * - Check if either user is silenced
	 * - Check friend-only DMs
	 * - Check message ratelimits
	 * - Check !<command> prefix & redirect message to BanchoBot
	 * - Apply message filters & silence if applicable
	 * - Truncate message
	 * - Store message in database
	 * - Enqueue away message, if applicable
	 */

	service.logger.Info(
		"Private message",
		"from", sender.Name(),
		"to", message.Target(),
		"content", message.Content(),
	)

	for recipient := range ps.ByName(message.Target()) {
		cap, ok := bancho.ClientWith[capabilities.Chat](recipient)
		if !ok {
			continue
		}
		cap.DeliverMessage(message)
	}
}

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
	channels          map[string]*Channel
	spectatorChannels map[int32]*SpectatorChannel
	// multiplayerChannels map[int32]*MultiplayerChannel

	logger *slog.Logger
}

func NewChatService() *ChatService {
	return &ChatService{
		spectatorChannels: make(map[int32]*SpectatorChannel),
		channels:          make(map[string]*Channel),
		logger:            slog.Default().With("component", "ChatService"),
	}
}

/* Regular Channels */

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
	channel, exists := service.channels[name]
	if !exists {
		return false
	}
	channel.RemoveAll() // <- kick all users out

	delete(service.channels, name)
	return true
}

/* Spectator Channels */

func (service *ChatService) CreateSpectatorChannel(host SpectatorHost) (*SpectatorChannel, bool) {
	if channel, exists := service.spectatorChannels[host.Id()]; exists {
		channel.SetHost(host)
		return channel, true
	}

	spec := NewSpectatorChannel(host)
	if success := service.RegisterSpectatorChannel(spec); !success {
		return nil, false
	}

	return spec, true
}

func (service *ChatService) RegisterSpectatorChannel(channel *SpectatorChannel) bool {
	if _, exists := service.spectatorChannels[channel.Host.Id()]; exists {
		return false
	}
	service.spectatorChannels[channel.Host.Id()] = channel
	service.logger.Info("Channel registered", "name", channel.name)
	return true
}

func (service *ChatService) GetSpectatorChannel(hostId int32) *SpectatorChannel {
	return service.spectatorChannels[hostId]
}

func (service *ChatService) GetSpectatorChannels() iter.Seq[*SpectatorChannel] {
	return maps.Values(service.spectatorChannels)
}

func (service *ChatService) RemoveSpectatorChannel(hostId int32) bool {
	channel, exists := service.spectatorChannels[hostId]
	if !exists {
		return false
	}
	channel.RemoveAll() // <- kick all users out

	delete(service.spectatorChannels, hostId)
	return true
}

func (service *ChatService) RemoveClient(client bancho.Client) {
	for channel := range service.GetChannels() {
		channel.Remove(client, true)
	}
	for channel := range service.GetSpectatorChannels() {
		if channel.Host.Session() != client.Session() {
			continue
		}
		service.RemoveSpectatorChannel(channel.Host.Id())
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

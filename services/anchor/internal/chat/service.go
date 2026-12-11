package chat

import (
	"iter"
	"log/slog"
	"maps"

	"github.com/osuTitanic/titanic/internal/schemas"
	"github.com/osuTitanic/titanic/services/anchor/internal/clients/bancho"
	"github.com/osuTitanic/titanic/services/anchor/internal/models"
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

func (service *ChatService) RemoveUserSession(session bancho.SessionId) {
	for channel := range service.GetChannels() {
		channel.Remove(session)
	}
}

// TODO: Private message handler ?

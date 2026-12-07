package chat

import (
	"log/slog"

	"github.com/osuTitanic/titanic/internal/schemas"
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
	return channel, true
}

func (service *ChatService) RegisterChannel(channel *Channel) bool {
	if _, exists := service.channels[channel.name]; exists {
		return false
	}
	service.channels[channel.name] = channel
	service.logger.Info("Channel registered", "name", channel.name, "autojoin", channel.autojoin)
	return true
}

func (service *ChatService) GetChannel(name string) *Channel {
	return service.channels[name]
}

// TODO: Private message handler ?

package chat

import (
	"iter"
	"log/slog"
	"slices"
	"sync"

	"github.com/osuTitanic/titanic/internal/schemas"
	"github.com/osuTitanic/titanic/internal/state"
	"github.com/osuTitanic/titanic/services/anchor/internal/clients/bancho"
	"github.com/osuTitanic/titanic/services/anchor/internal/clients/capabilities"
	"github.com/osuTitanic/titanic/services/anchor/internal/models"
)

type ChatService struct {
	mu sync.RWMutex

	channels          map[string]*Channel
	spectatorChannels map[int32]*SpectatorChannel
	// multiplayerChannels map[int32]*MultiplayerChannel

	filter *ChatFilter
	logger *slog.Logger
}

func NewChatService() *ChatService {
	return &ChatService{
		spectatorChannels: make(map[int32]*SpectatorChannel),
		channels:          make(map[string]*Channel),
		filter:            NewChatFilter(),
		logger:            slog.Default().With("component", "ChatService"),
	}
}

func (service *ChatService) Setup(app *state.State, banchobot bancho.Client) error {
	if err := service.filter.Populate(app.Filters); err != nil {
		return err
	}

	channels, err := app.Channels.All()
	if err != nil {
		return err
	}

	for _, channel := range channels {
		instance, ok := service.CreateChannel(channel, banchobot)
		if !ok {
			app.Logger.Warn("Failed to create channel", "name", channel.Name)
			continue
		}
		// Channels like #osu & #announce should be automatically joined upon login
		instance.SetAutojoin(slices.Contains(app.Config.AutojoinChannels, instance.Name()))
	}

	// Let BanchoBot join all channels
	for channel := range service.GetChannels() {
		channel.Add(banchobot)
	}
	return nil
}

/* Regular Channels */

func (service *ChatService) CreateChannel(schema *schemas.Channel, owner models.UserInfo) (*Channel, bool) {
	service.mu.Lock()
	defer service.mu.Unlock()

	if _, exists := service.channels[schema.Name]; exists {
		return nil, false
	}

	channel := NewChannel(schema, owner)
	channel.SetFilter(service.filter)
	if success := service.registerChannel(channel); !success {
		return nil, false
	}

	// TODO: deliver channel available to all users
	return channel, true
}

func (service *ChatService) RegisterChannel(channel *Channel) bool {
	service.mu.Lock()
	defer service.mu.Unlock()

	return service.registerChannel(channel)
}

func (service *ChatService) registerChannel(channel *Channel) bool {
	if _, exists := service.channels[channel.name]; exists {
		return false
	}
	service.channels[channel.name] = channel
	service.logger.Info("Channel registered", "name", channel.name)
	return true
}

func (service *ChatService) GetChannel(name string) *Channel {
	service.mu.RLock()
	defer service.mu.RUnlock()

	return service.channels[name]
}

func (service *ChatService) GetChannels() iter.Seq[*Channel] {
	service.mu.RLock()
	defer service.mu.RUnlock()

	return slices.Values(snapshot(service.channels))
}

func (service *ChatService) RemoveChannel(name string) bool {
	service.mu.Lock()
	channel, exists := service.channels[name]
	delete(service.channels, name)
	service.mu.Unlock()

	if !exists {
		return false
	}

	channel.RemoveAll() // <- kick all users out
	return true
}

/* Spectator Channels */

func (service *ChatService) CreateSpectatorChannel(host SpectatorHost) (*SpectatorChannel, bool) {
	spec := NewSpectatorChannel(host)
	spec.SetFilter(service.filter)

	service.mu.Lock()
	old := service.spectatorChannels[host.Id()]
	service.spectatorChannels[host.Id()] = spec
	service.mu.Unlock()

	// The old channel will be "removed" essentially now
	// since we don't track it in the map anymore
	if old != nil {
		old.RemoveAll() // <- kick all users out
	}

	service.logger.Info("Channel registered", "name", spec.name)
	return spec, true
}

func (service *ChatService) RegisterSpectatorChannel(channel *SpectatorChannel) bool {
	service.mu.Lock()
	defer service.mu.Unlock()

	return service.registerSpectatorChannel(channel)
}

func (service *ChatService) registerSpectatorChannel(channel *SpectatorChannel) bool {
	if _, exists := service.spectatorChannels[channel.Host.Id()]; exists {
		return false
	}

	service.spectatorChannels[channel.Host.Id()] = channel
	service.logger.Debug("Channel registered", "name", channel.name)
	return true
}

func (service *ChatService) GetSpectatorChannel(hostId int32) *SpectatorChannel {
	service.mu.RLock()
	defer service.mu.RUnlock()

	return service.spectatorChannels[hostId]
}

func (service *ChatService) GetSpectatorChannels() iter.Seq[*SpectatorChannel] {
	service.mu.RLock()
	defer service.mu.RUnlock()

	return slices.Values(snapshot(service.spectatorChannels))
}

func (service *ChatService) RemoveSpectatorChannel(hostId int32) bool {
	service.mu.Lock()
	channel, exists := service.spectatorChannels[hostId]
	delete(service.spectatorChannels, hostId)
	service.mu.Unlock()

	if !exists {
		return false
	}

	channel.RemoveAll() // <- kick all users out
	return true
}

func (service *ChatService) RemoveClient(client bancho.Client) {
	// Remove client from all (public) channels
	for channel := range service.GetChannels() {
		channel.Remove(client, true)
	}

	service.mu.Lock()

	// Remove the spectator channel for this user
	spec, exists := service.spectatorChannels[client.Id()]
	// Check if the client we just removed was the host of a spectator channel
	removeChannel := exists && spec.Host.Session() == client.Session()

	if removeChannel {
		delete(service.spectatorChannels, client.Id())
	}

	service.mu.Unlock()

	if removeChannel {
		spec.RemoveAll() // <- kick all users out
	}
}

func (service *ChatService) HandlePrivateMessage(sender bancho.Client, content string, targets ...bancho.Client) {
	if len(targets) == 0 {
		return
	}
	targetName := targets[0].Name()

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
		"to", targetName,
		"content", content,
	)

	message := NewMessage(
		sender,
		content,
		targetName,
	)
	for _, recipient := range targets {
		cap, ok := bancho.ClientWith[capabilities.Chat](recipient)
		if !ok {
			continue
		}
		cap.DeliverMessage(message)
	}
}

// Same function as in SessionCollection
// Maybe we should make them shared?

func snapshot[K comparable, V any](m map[K]V) []V {
	if len(m) == 0 {
		return nil
	}

	values := make([]V, 0, len(m))
	for _, value := range m {
		values = append(values, value)
	}
	return values
}

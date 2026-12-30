package chat

import (
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/Lekuruu/chio-go"
	"github.com/osuTitanic/titanic/internal/batcher"
	"github.com/osuTitanic/titanic/internal/discord"
	"github.com/osuTitanic/titanic/internal/schemas"
	"github.com/osuTitanic/titanic/internal/state"
	"github.com/osuTitanic/titanic/services/anchor/internal/clients/bancho"
	"github.com/osuTitanic/titanic/services/anchor/internal/clients/capabilities"
	"github.com/osuTitanic/titanic/services/anchor/internal/models"
	"github.com/osuTitanic/titanic/services/anchor/internal/players"
)

type BanchoBot interface {
	bancho.Client
	capabilities.Bot
}

type ChannelClient interface {
	bancho.Client
	capabilities.Channels
}

type ChatService struct {
	mu sync.RWMutex

	channels          map[string]*Channel
	spectatorChannels map[int32]*SpectatorChannel
	// multiplayerChannels map[int32]*MultiplayerChannel

	app       *state.State
	players   *players.PlayerService
	banchobot BanchoBot

	filter *ChatFilter
	logger *slog.Logger

	messages        *batcher.Batcher[*schemas.Message]
	privateMessages *batcher.Batcher[*schemas.DirectMessage]
}

func NewChatService() *ChatService {
	return &ChatService{
		spectatorChannels: make(map[int32]*SpectatorChannel),
		channels:          make(map[string]*Channel),
		filter:            NewChatFilter(),
		logger:            slog.Default().With("component", "ChatService"),
	}
}

func (service *ChatService) Setup(app *state.State, banchobot BanchoBot, ps *players.PlayerService) error {
	if banchobot == nil {
		return errors.New("banchobot is not initialized")
	}
	if ps == nil {
		return errors.New("player service is not initialized")
	}
	service.banchobot = banchobot
	service.players = ps
	service.app = app

	if err := service.filter.Populate(app.Filters); err != nil {
		service.logger.Warn("Failed to populate chat filters", "error", err)
	}

	// Using async batch writes for storing messages in the database

	service.messages = batcher.New(app.Messages.CreateMany, app.Messages.Create, batcher.Options[*schemas.Message]{
		Name:          "ChatMessages",
		MaxBatch:      100,
		WriteInterval: 250 * time.Millisecond,
		BufferSize:    4096,
	})
	service.privateMessages = batcher.New(app.Messages.CreateManyPrivate, app.Messages.CreatePrivate, batcher.Options[*schemas.DirectMessage]{
		Name:          "DirectMessages",
		MaxBatch:      100,
		WriteInterval: 250 * time.Millisecond,
		BufferSize:    4096,
	})

	channels, err := app.Channels.All()
	if err != nil {
		// Use a set of default channels to use as fallback
		// in case the database has nuked itself
		service.logger.Warn("Failed to fetch channels from database, falling back to defaults", "error", err)
		channels = defaultChannels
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
	for _, channel := range service.GetChannels() {
		channel.Add(banchobot)
	}
	return nil
}

func (service *ChatService) Close() {
	if service.messages != nil {
		service.messages.Close()
	}
	if service.privateMessages != nil {
		service.privateMessages.Close()
	}
}

/* Regular Channels */

func (service *ChatService) CreateChannel(schema *schemas.Channel, owner models.UserInfo) (*Channel, bool) {
	service.mu.Lock()
	defer service.mu.Unlock()

	if _, exists := service.channels[schema.Name]; exists {
		return nil, false
	}

	channel := NewChannel(schema, owner)
	channel.SetMessageWriter(service.messages)
	channel.SetFilter(service.filter)
	channel.banchobot = service.banchobot
	channel.app = service.app

	if success := service.registerChannel(channel); !success {
		return nil, false
	}

	// Successfully created the channel

	if !channel.Public() {
		return channel, true
	}

	// Let all users know that a new channel exists!

	for _, client := range service.players.With[ChannelClient]() {
		if !channel.CanRead(client) {
			continue
		}
		client.DeliverChannelUpdate(channel)
	}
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

func (service *ChatService) GetChannels() []*Channel {
	service.mu.RLock()
	defer service.mu.RUnlock()

	return snapshot(service.channels)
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
	spec.SetMessageWriter(service.messages)
	spec.banchobot = service.banchobot
	spec.app = service.app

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

func (service *ChatService) GetSpectatorChannels() []*SpectatorChannel {
	service.mu.RLock()
	defer service.mu.RUnlock()

	return snapshot(service.spectatorChannels)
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
	for _, channel := range service.GetChannels() {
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

func (service *ChatService) HandlePrivateMessage(sender bancho.Client, content string, targetName string) {
	if targetName == sender.Name() {
		// can't message yourself dumbass
		return
	}

	targets := service.players.ByName(targetName)
	if len(targets) == 0 {
		return
	}

	// select any of the targets to perform checks
	target := targets[0]

	if target.IsBlocked(sender.Id()) {
		if cap, ok := bancho.ClientWith[capabilities.Chat](sender); ok {
			// tell the client that the user they're trying to message has blocked them
			cap.DeliverTargetBlocked(targetName)
		}
		service.logger.Info("Failed to deliver private message", "from", sender.Name(), "to", targetName, "reason", "Target blocked sender")
		return
	}
	if sender.IsBlocked(target.Id()) {
		service.logger.Info("Failed to deliver private message", "from", sender.Name(), "to", targetName, "reason", "Sender blocked target")
		return
	}

	blockedDMs := target.FriendOnlyDMs() && !target.IsFriend(sender.Id()) &&
		// admins & moderators are able to bypass this
		// TODO: refactor this to use permissions.Set
		sender.Permissions()&(chio.PermissionsPeppy|chio.PermissionsFriend) == 0

	if blockedDMs {
		if cap, ok := bancho.ClientWith[capabilities.Chat](sender); ok {
			// tell the client that the user they're trying to message only accepts DMs from friends
			cap.DeliverTargetFriendOnlyDMs(targetName)
		}
		service.logger.Info("Failed to deliver private message", "from", sender.Name(), "to", targetName, "reason", "Friend-only DMs")
		return
	}
	// TODO: what the hell should happen if a sender who has friend-only dms turned on messages a non-friend ???

	// Check silence status
	if sender.Silenced(service.app) {
		service.logger.Info("Failed to deliver private message", "from", sender.Name(), "to", targetName, "reason", "Sender was silenced")
		return
	}
	if target.Silenced(service.app) {
		if cap, ok := bancho.ClientWith[capabilities.Chat](sender); ok {
			// tell the client that the user they're trying to message is silenced
			cap.DeliverTargetSilenced(targetName)
		}
		service.logger.Info("Failed to deliver private message", "from", sender.Name(), "to", targetName, "reason", "Target was silenced")
		return
	}

	// Check for ratelimits
	if cap, ok := bancho.ClientWith[capabilities.Chat](sender); ok && !cap.AllowMessage() {
		service.logger.Info("Failed to deliver private message", "from", sender.Name(), "to", targetName, "reason", "Ratelimited")
		sender.Silence(service.app, "Chat spamming", time.Minute)
		return
	}

	isBanchoBot := sender.Id() == service.banchobot.Id()

	redirectToBanchoBot := strings.HasPrefix(content, "!") && !isBanchoBot
	redirectToBanchoBot = redirectToBanchoBot || target.Id() == service.banchobot.Id()

	if redirectToBanchoBot {
		service.banchobot.HandleCommand(sender, content)
		return
	}

	if len(content) > 512 {
		content = content[:497] + "... (truncated)"
	}

	if service.filter != nil && !isBanchoBot {
		filtered, timeout, blocked := service.filter.Apply(content)
		content = filtered

		if blocked {
			reason := "Inappropriate discussion in private messages"

			if _, err := sender.Silence(service.app, reason, timeout); err != nil {
				service.logger.Warn("Failed to silence sender", "sender", sender.Name(), "error", err)
			}
			if err := service.app.Officer.Call(discord.OfficerTagModeration, fmt.Sprintf("Message: %s", content)); err != nil {
				service.logger.Warn("Failed to notify officer", "error", err)
			}
			return
		}
	}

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

	// Some messages should not be stored in the database
	if service.isIgnoredMessage(content) {
		return
	}

	// Deliver away message if client has set one
	if target.AwayMessage() != "" && target.ConsumeAwayMessage(sender.Id()) {
		cap, ok := bancho.ClientWith[capabilities.Chat](sender)
		if ok {
			msg := NewMessage(target, target.AwayMessage(), sender.Name())
			cap.DeliverAwayNotice(msg)
		}
	}

	record := &schemas.DirectMessage{
		SenderId: int(sender.Id()),
		TargetId: int(target.Id()),
		Message:  content,
		Read:     true, // TODO: Check for mark-as-read support
	}
	service.privateMessages.Push(record)
}

func (service *ChatService) isIgnoredMessage(content string) bool {
	if service.app == nil {
		return false
	}
	for _, prefix := range service.app.Config.IgnoredMessagePrefixes {
		if prefix != "" && strings.HasPrefix(content, prefix) {
			return true
		}
	}
	return false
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

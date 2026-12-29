package chat

import (
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"sync/atomic"
	"time"

	"github.com/Lekuruu/chio-go"
	"github.com/osuTitanic/titanic/internal/batcher"
	"github.com/osuTitanic/titanic/internal/discord"
	"github.com/osuTitanic/titanic/internal/schemas"
	"github.com/osuTitanic/titanic/internal/state"
	"github.com/osuTitanic/titanic/services/anchor/internal/clients/bancho"
	"github.com/osuTitanic/titanic/services/anchor/internal/clients/capabilities"
	"github.com/osuTitanic/titanic/services/anchor/internal/models"
)

type Channel struct {
	name  string
	topic string
	owner string

	public    bool
	autojoin  bool
	moderated bool

	permissionsRead  uint8
	permissionsWrite uint8

	sessions *bancho.SessionCollection[bancho.Client]
	messages *batcher.Batcher[*schemas.Message]

	logger *slog.Logger
	filter *ChatFilter

	banchobot BanchoBot
	app       *state.State

	needsUpdate atomic.Bool
}

func NewChannel(channelSchema *schemas.Channel, owner models.UserInfo) *Channel {
	return &Channel{
		name:             channelSchema.Name,
		topic:            channelSchema.Topic,
		owner:            owner.Name(),
		public:           owner.Name() == "BanchoBot",
		autojoin:         false,
		moderated:        false,
		permissionsRead:  uint8(channelSchema.ReadPermissions),
		permissionsWrite: uint8(channelSchema.WritePermissions),
		sessions:         bancho.NewSessionCollection[bancho.Client](),
		logger:           slog.Default().With("component", channelSchema.Name),
	}
}

func (channel *Channel) Name() string {
	return channel.name
}

func (channel *Channel) Topic() string {
	return channel.topic
}

func (channel *Channel) Owner() string {
	return channel.owner
}

func (channel *Channel) UserCount() int {
	return channel.sessions.TotalUsers()
}

func (channel *Channel) Autojoin() bool {
	return channel.autojoin
}

func (channel *Channel) SetAutojoin(autojoin bool) {
	channel.autojoin = autojoin
}

func (channel *Channel) Public() bool {
	return channel.public
}

func (channel *Channel) SetModerated(moderated bool) {
	channel.moderated = moderated
}

func (channel *Channel) SetFilter(filter *ChatFilter) {
	channel.filter = filter
}

func (channel *Channel) SetMessageWriter(writer *batcher.Batcher[*schemas.Message]) {
	channel.messages = writer
}

func (channel *Channel) CanRead(client models.UserPresence) bool {
	return client.Permissions()&channel.permissionsRead != 0
}

func (channel *Channel) CanWrite(client models.UserPresence) bool {
	// TODO: add our own permissions enum
	if channel.moderated {
		return client.Permissions()&chio.PermissionsFriend != 0 || client.Permissions()&chio.PermissionsPeppy != 0
	}
	return client.Permissions()&channel.permissionsWrite != 0
}

func (channel *Channel) Add(client bancho.Client) bool {
	success := channel.sessions.Add(client)

	if cap, canReceive := bancho.ClientWith[capabilities.Channels](client); canReceive {
		if !success {
			cap.DeliverChannelRevoked(channel.Name())
		} else {
			cap.DeliverChannelJoined(channel)
		}
	}

	// TODO: For irc clients, we need to deliver the names of each user.
	// 		 Too lazy to add that right now, but here is how it would look kinda.
	/*
		if cap, canReceive := bancho.ClientWith[capabilities.ChannelMembers](client); canReceive {
			// cap.DeliverChannelMembers(channel, channel.sessions...)
		}
	*/

	if success {
		channel.logger.Info(
			"User joined",
			"id", client.Id(),
			"name", client.Name(),
			"session", client.Session(),
		)
		channel.broadcastJoin(client)
		channel.needsUpdate.Store(true)
	}
	return success
}

func (channel *Channel) Remove(client bancho.Client, kick bool) bool {
	if !channel.sessions.Remove(client.Session()) {
		return false
	}

	if kick {
		if cap, canReceive := bancho.ClientWith[capabilities.Channels](client); canReceive {
			cap.DeliverChannelRevoked(channel.Name())
		}
	}

	if !kick {
		channel.logger.Info(
			"User left",
			"id", client.Id(),
			"name", client.Name(),
			"session", client.Session(),
		)
	}
	channel.broadcastPart(client)
	channel.needsUpdate.Store(true)
	return true
}

func (channel *Channel) RemoveAll() {
	channel.broadcastRevoked()
	channel.sessions.Clear()
	channel.needsUpdate.Store(true)
}

// ConsumeUpdate returns whether this channel needs an
// update & resets the flag. Used by the channel update task.
func (channel *Channel) ConsumeUpdate() bool {
	return channel.needsUpdate.Swap(false)
}

func (channel *Channel) SendMessage(sender bancho.Client, content string) {
	_, inChannel := channel.sessions.BySession(sender.Session())
	if !inChannel {
		if cap, ok := bancho.ClientWith[capabilities.Channels](sender); ok {
			cap.DeliverChannelRevoked(channel.Name())
		}
		channel.logger.Info("Failed to deliver message", "from", sender.Name(), "reason", "User not in channel")
		return
	}

	// Check send permissions
	if !channel.CanWrite(sender) {
		channel.logger.Info("Failed to deliver message", "from", sender.Name(), "reason", "Missing write permissions")
		return
	}
	if sender.Silenced(channel.app) {
		channel.logger.Info("Failed to deliver message", "from", sender.Name(), "reason", "Sender was silenced")
		return
	}

	// Check for ratelimits
	if cap, ok := bancho.ClientWith[capabilities.Chat](sender); ok && !cap.AllowMessage() {
		channel.logger.Info("Failed to deliver message", "from", sender.Name(), "reason", "Ratelimited")
		sender.Silence(channel.app, "Chat spamming", time.Minute)
		return
	}

	isBanchoBot := false

	if channel.banchobot != nil {
		isBanchoBot = sender.Id() == channel.banchobot.Id()

		if strings.HasPrefix(content, "!") && !isBanchoBot {
			channel.banchobot.HandleCommand(sender, content)
			return
		}
	}

	if len(content) > 512 {
		content = content[:497] + "... (truncated)"
	}

	if channel.filter != nil && !isBanchoBot {
		filtered, timeout, blocked := channel.filter.Apply(content)
		content = filtered

		if blocked {
			reason := fmt.Sprintf("Inappropriate discussion in %s", channel.Name())

			_, err := sender.Silence(channel.app, reason, timeout)
			if err != nil {
				channel.logger.Warn("Failed to silence sender", "sender", sender.Name(), "error", err)
			}
			if cap, ok := bancho.ClientWith[capabilities.Notifications](sender); ok {
				cap.DeliverInfringementDuration(sender.SilenceRemaining())
			}

			if channel.app == nil {
				return
			}
			if err := channel.app.Officer.Call(discord.OfficerTagModeration, fmt.Sprintf("Message: %s", content)); err != nil {
				channel.logger.Warn("Failed to notify officer", "error", err)
			}
			return
		}
	}

	channel.logger.Info(
		"Message sent",
		"sender", sender.Name(),
		"content", content,
	)
	msg := NewMessage(
		sender,
		content,
		channel.Name(),
	)
	channel.broadcastMessage(msg, sender.Session())

	if err := channel.publishMessage(msg); err != nil {
		channel.logger.Warn("Failed to publish message", "error", err)
	}
}

func (channel *Channel) broadcastJoin(target bancho.Client) {
	for user := range channel.sessions.With[capabilities.ChannelMembers]() {
		user.DeliverChannelMemberJoined(channel, target)
	}
}

func (channel *Channel) broadcastPart(target bancho.Client) {
	for user := range channel.sessions.With[capabilities.ChannelMembers]() {
		user.DeliverChannelMemberLeft(channel, target)
	}
}

func (channel *Channel) broadcastRevoked() {
	for user := range channel.sessions.With[capabilities.Channels]() {
		user.DeliverChannelRevoked(channel.Name())
	}
}

func (channel *Channel) broadcastMessage(msg *Message, ignore ...bancho.SessionId) {
	for session := range channel.sessions.With[capabilities.Chat](ignore...) {
		session.DeliverMessage(msg)
	}
}

func (channel *Channel) publishMessage(msg *Message) error {
	/* Publish to database */

	record := &schemas.Message{
		SenderId: int(msg.SenderId()),
		Target:   msg.Target(),
		Message:  msg.Content(),
	}
	if channel.messages != nil {
		channel.messages.Push(record)
	}

	/* Publish to webhook */

	if channel.app == nil {
		return nil
	}
	if channel.app.Config.ChatWebhookUrl == "" {
		// disabled
		return nil
	}
	if !slices.Contains(channel.app.Config.ChatWebhookChannels, channel.Name()) {
		// channel not mirrored
		return nil
	}

	// Prevent @ mentions from being parsed as mentions
	messageContent := strings.ReplaceAll(msg.Content(), "@", "@\u200b")

	// Replace \x01ACTION with username
	messageContent = strings.ReplaceAll(messageContent, "\x01ACTION", "*"+msg.Sender())
	messageContent = strings.TrimSuffix(messageContent, "\x01")

	avatarUrl := fmt.Sprintf(
		"%s/a/%d",
		channel.app.Config.OsuBaseUrl(),
		msg.SenderId(),
	)
	webhook := discord.Webhook{
		URL:       channel.app.Config.ChatWebhookUrl,
		Content:   new(messageContent),
		Username:  new(msg.Sender()),
		AvatarURL: new(avatarUrl),
	}
	go func() {
		if err := webhook.Post(); err != nil {
			channel.logger.Warn("Failed to post chat webhook", "error", err)
		}
	}()
	return nil
}

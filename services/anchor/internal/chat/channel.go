package chat

import (
	"log/slog"
	"sync/atomic"

	"github.com/Lekuruu/chio-go"
	"github.com/osuTitanic/titanic/internal/schemas"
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
	logger   *slog.Logger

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

func (channel *Channel) SendMessage(sender bancho.Client, content string, app *state.State) {
	_, inChannel := channel.sessions.BySession(sender.Session())
	if !inChannel {
		if cap, ok := bancho.ClientWith[capabilities.Channels](sender); ok {
			cap.DeliverChannelRevoked(channel.Name())
		}
		channel.logger.Info("Failed to deliver message", "from", sender.Name(), "reason", "User not in channel")
		return
	}

	if !channel.CanWrite(sender) {
		channel.logger.Info("Failed to deliver message", "from", sender.Name(), "reason", "Missing write permissions")
		return
	}
	if sender.Silenced(app) {
		channel.logger.Info("Failed to deliver message", "from", sender.Name(), "reason", "Sender was silenced")
		return
	}

	if strings.HasPrefix(content, "!") {
		// TODO: Redirect to BanchoBot
		return
	}

	if len(content) > 512 {
		content = content[:497] + "... (truncated)"
	}

	// TODO: Check sender message ratelimits
	// TODO: Apply chat filters & silence user if necessary

	channel.logger.Info(
		"Message sent",
		"sender", sender.Name(),
		"content", content,
	)

	msg := &Message{
		sender:  sender,
		content: content,
		target:  channel.Name(),
	}
	for session := range channel.sessions.With[capabilities.Chat](sender.Session()) {
		session.DeliverMessage(msg)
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

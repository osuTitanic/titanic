package chat

import (
	"log/slog"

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
		channel.broadcastChannelUpdate()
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
	channel.broadcastChannelUpdate()
	return true
}

func (channel *Channel) RemoveAll() {
	channel.broadcastRevoked()
	channel.sessions.Clear()
}

func (channel *Channel) SendMessage(sender bancho.Client, content string) {
	/*
	 * TODO:
	 * - Validate the message
	 * 	- Check if sender is in channel
	 *  - Check if sender has write permissions
	 *  - Check if sender is silenced
	 *  - Check sender message ratelimits
	 * - Check for !<command> prefix & redirect message to BanchoBot
	 * - Truncate message
	 * - Apply chat filters & silence user if necessary
	 * - Save message in database
	 * - Broadcast message to webhook
	 */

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

func (channel *Channel) broadcastChannelUpdate() {
	for user := range channel.sessions.With[capabilities.Channels]() {
		user.DeliverChannelUpdate(channel)
	}
	// TODO: these updates can be pretty expensive.
	// 		 ideally, we want to queue these updates and perform them on a less frequent schedule.
}

func (channel *Channel) broadcastRevoked() {
	for user := range channel.sessions.With[capabilities.Channels]() {
		user.DeliverChannelRevoked(channel.Name())
	}
}

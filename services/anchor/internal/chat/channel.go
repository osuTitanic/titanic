package chat

import (
	"log/slog"

	"github.com/Lekuruu/chio-go"
	"github.com/osuTitanic/titanic/internal/schemas"
	"github.com/osuTitanic/titanic/services/anchor/internal/clients/bancho"
	"github.com/osuTitanic/titanic/services/anchor/internal/clients/capabilities"
	"github.com/osuTitanic/titanic/services/anchor/internal/models"
)

type ChannelUser interface {
	bancho.Client
	capabilities.Chat
	capabilities.Channels
}

type Channel struct {
	name  string
	topic string
	owner string

	public    bool
	autojoin  bool
	moderated bool

	permissionsRead  uint8
	permissionsWrite uint8

	sessions *bancho.SessionCollection[ChannelUser]
	logger   *slog.Logger
}

func NewChannel(channelSchema *schemas.Channel, owner models.UserInfo) *Channel {
	return &Channel{
		name:             channelSchema.Name,
		topic:            channelSchema.Topic,
		owner:            owner.Name(),
		public:           owner.Name() == "BanchoBot",
		autojoin:         channelSchema.Name == "#osu" || channelSchema.Name == "#announce", // TODO: determine from config or nuke config value for this
		moderated:        false,
		permissionsRead:  uint8(channelSchema.ReadPermissions),
		permissionsWrite: uint8(channelSchema.WritePermissions),
		sessions:         bancho.NewSessionCollection[ChannelUser](),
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

func (channel *Channel) AutoJoin() bool {
	return channel.autojoin
}

func (channel *Channel) Public() bool {
	return channel.public
}

func (channel *Channel) SetModerated(moderated bool) {
	channel.moderated = moderated
}

func (channel *Channel) CanRead(user models.UserPresence) bool {
	return user.Permissions()&channel.permissionsRead != 0
}

func (channel *Channel) CanWrite(user models.UserPresence) bool {
	// TODO: test if this actually works lol
	if channel.moderated {
		return user.Permissions()&chio.PermissionsFriend != 0 || user.Permissions()&chio.PermissionsPeppy != 0
	}
	return user.Permissions()&channel.permissionsWrite != 0
}

func (channel *Channel) Add(user ChannelUser) bool {
	// TODO: revoked / success feedback for client
	return channel.sessions.Add(user)
}

func (channel *Channel) Remove(session bancho.SessionId) bool {
	// TODO: revoked feedback (if we even want that)
	return channel.sessions.Remove(session)
}

func (channel *Channel) SendMessage(sender ChannelUser, content string) {
	msg := &Message{
		sender:  sender,
		content: content,
		target:  channel.Name(),
	}
	for session := range channel.sessions.With[capabilities.Chat]() {
		session.DeliverMessage(msg)
	}
}

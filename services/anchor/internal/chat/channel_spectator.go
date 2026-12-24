package chat

import (
	"fmt"
	"log/slog"

	"github.com/Lekuruu/chio-go"
	"github.com/osuTitanic/titanic/services/anchor/internal/clients/bancho"
	"github.com/osuTitanic/titanic/services/anchor/internal/clients/capabilities"
	"github.com/osuTitanic/titanic/services/anchor/internal/models"
)

type SpectatorHost interface {
	bancho.Client
	capabilities.SpectatorHost
}

type SpectatorChannel struct {
	Channel
	Host SpectatorHost
}

func NewSpectatorChannel(host SpectatorHost) *SpectatorChannel {
	return &SpectatorChannel{
		name:             fmt.Sprintf("#spec_%d", host.Id()),
		topic:            fmt.Sprintf("%s's spectator channel", host.Name()),
		owner:            host.Name(),
		public:           false,
		autojoin:         false,
		moderated:        false,
		permissionsRead:  chio.PermissionsRegular, // TODO: add our own permissions enum
		permissionsWrite: chio.PermissionsRegular,
		sessions:         bancho.NewSessionCollection[bancho.Client](),
		logger:           slog.Default().With("component", fmt.Sprintf("#spec_%d", host.Id())),

		Host: host,
	}
}

func (channel *SpectatorChannel) Name() string {
	return "#spectator"
}

func (channel *SpectatorChannel) SetHost(host SpectatorHost) {
	channel.RemoveAll()
	channel.Host = host
}

func (channel *SpectatorChannel) Add(client bancho.Client) bool {
	if success := channel.Channel.Add(client); success {
		channel.broadcastSpectatorJoined(client)
		channel.ensureHostJoined()
		return true
	}
	return false
}

func (channel *SpectatorChannel) Remove(client bancho.Client, kick bool) bool {
	if success := channel.Channel.Remove(client, kick); success {
		channel.broadcastSpectatorPart(client)
		return true
	}
	return false
}

func (channel *SpectatorChannel) SendFrames(bundle models.ReplayFrameBundle) {
	for spectator := range channel.sessions.With[capabilities.Spectator]() {
		spectator.DeliverFrames(bundle)
	}
}

func (channel *SpectatorChannel) broadcastSpectatorJoined(target bancho.Client) {
	if target.Id() == channel.Host.Id() {
		return
	}
	channel.Host.DeliverSpectatorJoined(target)

	for spectator := range channel.sessions.With[capabilities.Spectator]() {
		spectator.DeliverFellowSpectatorJoined(target)
	}
}

func (channel *SpectatorChannel) broadcastSpectatorPart(target bancho.Client) {
	if target.Id() == channel.Host.Id() {
		return
	}
	channel.Host.DeliverSpectatorLeft(target)

	for spectator := range channel.sessions.With[capabilities.Spectator]() {
		spectator.DeliverFellowSpectatorLeft(target)
	}
}

func (channel *SpectatorChannel) BroadcastSpectatorCantSpectate(target bancho.Client) {
	if target.Id() == channel.Host.Id() {
		return
	}
	channel.Host.DeliverSpectatorCantSpectate(target)

	for spectator := range channel.sessions.With[capabilities.Spectator]() {
		spectator.DeliverFellowSpectatorCantSpectate(target)
	}
}

func (channel *SpectatorChannel) BroadcastStats(target models.UserInfo) {
	for user := range channel.sessions.With[capabilities.Stats]() {
		user.DeliverStatsForced(target)
	}
}

func (channel *SpectatorChannel) ensureHostJoined() {
	_, hostExists := channel.sessions.BySession(channel.Host.Session())
	if !hostExists {
		channel.Add(channel.Host)
	}
}

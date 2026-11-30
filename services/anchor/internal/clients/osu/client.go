package osu

import (
	"cmp"
	"io"
	"time"

	"github.com/Lekuruu/chio-go/pkg/chio"
	"github.com/osuTitanic/titanic/internal/state"
	"github.com/osuTitanic/titanic/services/anchor/internal/clients/bancho"
	"github.com/osuTitanic/titanic/services/anchor/internal/clients/capabilities"
)

type OsuClient struct {
	bancho.ClientBase

	capabilities.Presence
	capabilities.Stats
	capabilities.Friends
	capabilities.Notifications

	capabilities.Chat
	capabilities.Channels

	capabilities.Spectator
	capabilities.SpectatorHost

	capabilities.Multiplayer
	capabilities.MultiplayerObserver

	Info         *ClientInfo
	LastResponse time.Time

	adapter io.ReadWriteCloser
	io      *chio.Client
}

func (client *OsuClient) OnLoginReceived(
	username string,
	password string,
	clientInfo string,
	app *state.State,
) bool {
	client.Logger.Debug(
		"Login received",
		"username", username,
		"password", password,
		"client", clientInfo,
	)

	info, err := NewClientInfo(clientInfo)
	if err != nil {
		client.Logger.Error("Failed to parse client", "err", err)
		return false
	}

	// Some sanity checks to see if the clients are valid
	if info.SupportsClientHash() && info.Identifier.EmptyAdapters() {
		client.Logger.Warn("Client sent empty adapters hash, despite supporting client hashes")
		return false
	}
	if info.SupportsUniqueIDs() && info.Identifier.UnknownUniqueIDs() {
		client.Logger.Warn("Client sent unknown unique ids, despite supporting unique ids")
		return false
	}

	// TODO: mcosu handler

	client.Logger.Info(
		"Login attempt",
		"username", username,
		"version", info.Version.String(),
	)
	client.Info = info
	client.LastResponse = time.Now()

	client.io = chio.GetClient(cmp.Or(info.ProtocolVersion, info.Version.Build))
	if client.io == nil {
		client.Logger.Error("Failed to find chio client")
		return false
	}

	client.io.WriteProtocolNegotiation(
		client.adapter,
		int32(client.io.ProtocolVersion),
	)

	// TODO: login handler
	client.io.WriteLoginReply(client.adapter, 2)
	return true
}

func (client *OsuClient) OnPacketReceived(packet *chio.BanchoPacket, app *state.State) error {
	client.Logger.Debug(
		"Packet received",
		"id", packet.Id,
		"data", packet.Data,
	)

	// TODO: packet handler
	return nil
}

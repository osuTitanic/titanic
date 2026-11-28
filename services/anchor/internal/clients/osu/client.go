package osu

import (
	"io"

	"github.com/Lekuruu/chio-go/pkg/chio"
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

	adapter io.ReadWriteCloser
	io      *chio.Client
}

func (client *OsuClient) OnLoginReceived(username string, password string, clientInfo string) bool {
	client.Logger.Debug(
		"Login received",
		"username", username,
		"password", password,
		"client", clientInfo,
	)

	// TODO: parse client info & sent version to assign client io
	client.io = chio.GetClient(2013802)

	// TODO: login handler
	client.io.WriteLoginReply(client.adapter, 2)
	return true
}

func (client *OsuClient) OnPacketReceived(packet *chio.BanchoPacket) error {
	client.Logger.Debug(
		"Packet received",
		"id", packet.Id,
		"data", packet.Data,
	)

	// TODO: packet handler
	return nil
}

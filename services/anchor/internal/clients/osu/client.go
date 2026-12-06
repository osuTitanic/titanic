package osu

import (
	"cmp"
	"errors"
	"io"
	"time"

	"github.com/Lekuruu/chio-go"
	"github.com/osuTitanic/titanic/internal/authentication"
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

/*
 * Login
 */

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

	user, err := app.Users.ByNameCaseInsensitive(
		username,
		"Stats",
		"Groups",
		"Groups.Group",
		"Relationships",
		"TargetRelationships",
	)
	if err != nil {
		client.Logger.Error("Failed to fetch user", "username", username, "err", err)
		client.DeliverError(chio.ServerError)
		return false
	}
	if user == nil {
		client.Logger.Warn("Login attempt failed", "reason", "user not found")
		client.DeliverError(chio.InvalidLogin)
		return false
	}
	if !authentication.VerifyPasswordHashFromMd5(password, user.Bcrypt) {
		client.Logger.Warn("Login attempt failed", "reason", "authentication error")
		client.DeliverError(chio.InvalidLogin)
		return false
	}

	if user.Restricted {
		client.Logger.Warn("Login attempt failed", "reason", "restricted")
		client.DeliverError(chio.UserBanned)
		return false
	}
	if !user.Activated {
		client.Logger.Warn("Login attempt failed", "reason", "not activated")
		client.DeliverError(chio.UserInactive)
		return false
	}

	client.ApplyUser(user, user.PreferredMode)
	client.UpdateGeolocation(client.Info.DisplayCity, app.Location)

	if client.Info.FriendOnlyDMs == nil {
		client.Info.FriendOnlyDMs = &user.FriendOnlyDMs
	}

	// TODO: Maintenance mode
	// TODO: Client verification
	// TODO: Logout other session
	// TODO: Tournament client management
	// TODO: Create missing stats entries
	// TODO: Multiaccounting checks
	// TODO: Fetch rank, status, etc. from redis
	// TODO: Activity submission
	// TODO: Store login attempt in db

	client.OnLoginSuccess()
	return true
}

func (client *OsuClient) OnLoginSuccess() {
	client.io.WriteLoginReply(client.adapter, client.Id())
	client.io.WriteLoginPermissions(client.adapter, client.Permissions())
	// TODO: ...
}

/*
 * Packets
 */

func (client *OsuClient) OnPacketReceived(packet *chio.BanchoPacket, app *state.State) error {
	client.Logger.Debug(
		"Packet received",
		"id", packet.Id,
		"data", packet.Data,
	)

	// TODO: packet handler
	return nil
}

/*
 * Capabilities / Notifications
 */

func (client *OsuClient) DeliverAnnouncement(message string) error {
	return client.io.WriteAnnouncement(client.adapter, message)
}

func (client *OsuClient) DeliverRestartNotice(retryAfter time.Duration) error {
	return client.io.WriteRestart(client.adapter, int32(retryAfter.Milliseconds()))
}

func (client *OsuClient) DeliverInfringementDuration(until time.Duration) error {
	return client.io.WriteSilenceInfo(client.adapter, int32(until.Seconds()))
}

func (client *OsuClient) DeliverError(code int32, messages ...string) (err error) {
	for _, message := range messages {
		err = errors.Join(err, client.DeliverAnnouncement(message))
	}
	if code < 0 {
		err = errors.Join(err, client.io.WriteLoginReply(client.adapter, code))
	}
	return err
}

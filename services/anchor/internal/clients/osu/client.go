package osu

import (
	"cmp"
	"errors"
	"io"
	"slices"
	"time"

	"github.com/Lekuruu/chio-go"
	"github.com/osuTitanic/titanic/internal/authentication"
	"github.com/osuTitanic/titanic/services/anchor/internal/chat"
	"github.com/osuTitanic/titanic/services/anchor/internal/clients/bancho"
	"github.com/osuTitanic/titanic/services/anchor/internal/clients/capabilities"
	"github.com/osuTitanic/titanic/services/anchor/internal/models"
	"github.com/osuTitanic/titanic/services/anchor/internal/server"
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

	Info           *ClientInfo
	Protocol       server.ProtocolType
	PresenceFilter PresenceFilter

	Spectators *chat.SpectatorChannel
	Spectating bancho.Client

	LastResponse time.Time
	LastPong     time.Time

	scheduledClose bool
	loggedIn       bool

	adapter io.ReadWriteCloser
	io      *chio.Client
}

func (client *OsuClient) DistributeStats(ctx *server.Context) {
	client.io.WriteUserStats(client.adapter, client)

	if client.Spectators != nil {
		// Spectators require the status of a player fast
		// Otherwise the map won't start and/or the wrong map loads in
		client.Spectators.BroadcastStats(client)
	}

	ctx.Players.BroadcastStats(client)
}

func (client *OsuClient) Close(reason string) error {
	client.Logger.Info("Connection closed", "reason", reason)
	client.scheduledClose = true
	return client.adapter.Close() // <- this will trigger an io.EOF & handler function will call close(...) for cleanup
}

func (client *OsuClient) close(ctx *server.Context) error {
	if !client.loggedIn {
		return nil
	}
	if !client.scheduledClose {
		client.Logger.Warn("Connection closed unexpectedly")
	}

	session := client.Session()
	ctx.Players.Remove(session)
	ctx.Chat.RemoveClient(client)
	client.Spectators = nil
	client.Spectating = nil
	client.loggedIn = false
	return nil
}

/*
 * Login
 */

func (client *OsuClient) OnLoginReceived(
	username string,
	password string,
	clientInfo string,
	ctx *server.Context,
) (success bool) {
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

	user, err := ctx.State.Users.ByNameCaseInsensitive(
		username,
		"Stats",
		"Groups",
		"Groups.Group",
		"Relationships",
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
	// TODO: Check if restriction has expired

	client.ApplyUser(user, user.PreferredMode)
	client.UpdateGeolocation(client.Info.DisplayCity, ctx.State.Location)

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

	// Create our spectator channel
	if client.Spectators, success = ctx.Chat.CreateSpectatorChannel(client); !success {
		client.Logger.Warn("Failed to create spectator channel")
	}

	client.loggedIn = true
	client.OnLoginSuccess(ctx)
	return true
}

func (client *OsuClient) OnLoginSuccess(ctx *server.Context) {
	client.io.WriteLoginReply(client.adapter, client.Id())
	client.io.WriteLoginPermissions(client.adapter, client.Permissions())

	client.io.WriteFriendsList(client.adapter, client.FriendIds())
	client.io.WriteTitleUpdate(client.adapter, ctx.State.Config.MenuIconImage, ctx.State.Config.MenuIconUrl)

	client.io.WriteUserPresence(client.adapter, client)
	client.io.WriteUserStats(client.adapter, client)

	users := slices.Collect(ctx.Players.PrimaryWith[models.UserInfo]())
	client.DeliverUserPresence(users...)
	ctx.Players.Add(client)

	for channel := range ctx.Chat.GetChannels() {
		if !channel.Public() {
			continue
		}
		if channel.Autojoin() {
			channel.Add(client) // <- automatically add client since the channel is autojoin
			client.io.WriteChannelAvailableAutojoin(client.adapter, channel)
			continue
		}
		client.io.WriteChannelAvailable(client.adapter, channel)
	}
	client.io.WriteChannelInfoComplete(client.adapter)

	// TODO: deliver remaining silence duration
	// TODO: deliver all players that are in lobby

	// TODO: deliver all ref matches
}

/*
 * Packets
 */

func (client *OsuClient) OnPacketReceived(packet *chio.BanchoPacket, ctx *server.Context) error {
	client.Logger.Debug("Packet received", "id", packet.Id, "data", packet.Data)
	client.LastResponse = time.Now()
	return DispatchHandler(packet, ctx, client)
}

/*
 * Capabilities / Users
 */

func (client *OsuClient) DeliverUserPresence(users ...models.UserInfo) error {
	if len(users) <= 0 {
		return nil
	}
	if len(users) == 1 {
		return client.io.WriteUserPresenceSingle(client.adapter, users[0])
	}
	return client.io.WriteUserPresenceBundle(client.adapter, &userInfoList{users})
}

func (client *OsuClient) DeliverStats(users ...models.UserInfo) error {
	if !client.io.RequiresStatusUpdates {
		// Client will request stats updates itself when user presses F9
		return nil
	}
	return client.DeliverStatsForced(users...)
}

func (client *OsuClient) DeliverStatsForced(users ...models.UserInfo) error {
	for _, user := range users {
		if err := client.io.WriteUserStats(client.adapter, user); err != nil {
			return err
		}
	}
	return nil
}

func (client *OsuClient) DeliverUserOffline(user models.UserInfo) error {
	// TODO: introduce our own enum for quit state or add one to chio
	return client.io.WriteUserQuit(client.adapter, user, chio.QuitStateGone)
}

func (client *OsuClient) DeliverFriends(users ...models.UserInfo) error {
	var friendIds []int32
	for _, user := range users {
		friendIds = append(friendIds, user.Id())
	}
	return client.io.WriteFriendsList(client.adapter, friendIds)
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

/*
 * Capabilities / Ping
 */

func (client *OsuClient) DeliverPing() error {
	if client.Protocol == server.ProtocolTypeHttp {
		// ping packet is not useful for http clients
		// it only makes the client spam more requests to the server
		return nil
	}
	return client.io.WritePing(client.adapter)
}

func (client *OsuClient) RequiresPing() bool {
	const pingInterval = time.Second * 12
	return time.Since(client.LastResponse) > pingInterval
}

func (client *OsuClient) HasTimedOut() bool {
	const clientTimeout = time.Second * 120
	return time.Since(client.LastResponse) > clientTimeout
}

/*
 * Capabilities / Chat
 */

func (client *OsuClient) DeliverMessage(msg models.Message) error {
	return client.io.WriteMessage(client.adapter, client.resolveChannelMessage(msg))
}

func (client *OsuClient) DeliverAwayNotice(string) error {
	return nil // TODO
}

func (client *OsuClient) DeliverChannelJoined(channel models.Channel) error {
	return client.io.WriteChannelJoinSuccess(client.adapter, client.resolveChannelName(channel.Name()))
}

func (client *OsuClient) DeliverChannelRevoked(channelName string) error {
	return client.io.WriteChannelRevoked(client.adapter, client.resolveChannelName(channelName))
}

func (client *OsuClient) DeliverChannelList(channels ...models.Channel) (err error) {
	for _, channel := range channels {
		if !channel.Public() {
			continue
		}
		channel = client.resolveChannelInfo(channel)

		if channel.Autojoin() {
			err = client.io.WriteChannelAvailableAutojoin(client.adapter, channel)
		} else {
			err = client.io.WriteChannelAvailable(client.adapter, channel)
		}

		if err != nil {
			return err
		}
	}
	return client.io.WriteChannelInfoComplete(client.adapter)
}

func (client *OsuClient) DeliverChannelUpdate(channel models.Channel) error {
	return client.io.WriteChannelAvailable(client.adapter, client.resolveChannelInfo(channel))
}

/*
 * Capabilities / Spectator
 */

func (client *OsuClient) DeliverFrames(bundle models.ReplayFrameBundle) error {
	return client.io.WriteSpectateFrames(client.adapter, replayFrameBundleOut{bundle}) // RAHHHHHHHHHHHH
}

func (client *OsuClient) DeliverFellowSpectatorJoined(target models.UserInfo) error {
	return client.io.WriteFellowSpectatorJoined(client.adapter, target.Id())
}

func (client *OsuClient) DeliverFellowSpectatorLeft(target models.UserInfo) error {
	return client.io.WriteFellowSpectatorLeft(client.adapter, target.Id())
}

func (client *OsuClient) DeliverFellowSpectatorCantSpectate(target models.UserInfo) error {
	return client.io.WriteSpectatorCantSpectate(client.adapter, target.Id())
}

func (client *OsuClient) DeliverSpectatorJoined(target models.UserInfo) error {
	return client.io.WriteSpectatorJoined(client.adapter, target.Id())
}

func (client *OsuClient) DeliverSpectatorLeft(target models.UserInfo) error {
	return client.io.WriteSpectatorLeft(client.adapter, target.Id())
}

func (client *OsuClient) DeliverSpectatorCantSpectate(target models.UserInfo) error {
	return client.io.WriteSpectatorCantSpectate(client.adapter, target.Id())
}

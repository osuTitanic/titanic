package osu

import (
	"cmp"
	"context"
	"errors"
	"io"
	"log/slog"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/Lekuruu/chio-go"
	"github.com/osuTitanic/titanic/internal/authentication"
	internal "github.com/osuTitanic/titanic/internal/bancho"
	"github.com/osuTitanic/titanic/internal/clients"
	"github.com/osuTitanic/titanic/internal/constants"
	"github.com/osuTitanic/titanic/internal/permissions"
	"github.com/osuTitanic/titanic/internal/schemas"
	"github.com/osuTitanic/titanic/internal/state"
	"github.com/osuTitanic/titanic/services/anchor/internal/chat"
	"github.com/osuTitanic/titanic/services/anchor/internal/clients/bancho"
	"github.com/osuTitanic/titanic/services/anchor/internal/clients/capabilities"
	"github.com/osuTitanic/titanic/services/anchor/internal/models"
	"github.com/osuTitanic/titanic/services/anchor/internal/server"
	"github.com/osuTitanic/titanic/services/anchor/internal/util"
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
	LastPing     time.Time
	LastPong     time.Time

	messageLimiter *util.RateLimiter
	inviteLimiter  *util.RateLimiter

	loggedIn bool

	closeScheduled atomic.Bool
	closeOnce      sync.Once

	adapter io.ReadWriteCloser
	app     *server.AppContext
	io      *chio.Client
}

func NewOsuClient(ctx *server.Context) *OsuClient {
	return &OsuClient{
		Logger:         slog.Default().With("component", ctx.Identifier),
		Identifier:     ctx.Identifier,
		Protocol:       ctx.Protocol,
		PresenceFilter: PresenceFilterAll,
		messageLimiter: util.NewRateLimiter(60, time.Minute, 10*time.Second),
		inviteLimiter:  util.NewRateLimiter(10, time.Second*20, 10*time.Second),
		app:            ctx.AppContext,
		adapter:        ctx.Adapter,
	}
}

func (client *OsuClient) Close(reason string) error {
	client.Logger.Info("Connection closed", "reason", reason)
	client.closeScheduled.Store(true)

	err := client.adapter.Close()
	client.close()
	return err
}

func (client *OsuClient) close() {
	client.closeOnce.Do(func() {
		if !client.loggedIn {
			return
		}
		if !client.closeScheduled.Load() {
			client.Logger.Warn("Connection closed unexpectedly")
		}

		if client.Spectating != nil {
			handleStopSpectating(client, nil)
		}

		session := client.Session()
		client.app.Players.Remove(session)
		client.app.Chat.RemoveClient(client)
		client.loggedIn = false

		// If no other client is online, we can nuke the status cache from redis
		if otherExists := client.app.Players.ByIdExists(client.Id()); !otherExists {
			client.ClearStatus(client.app.State)
		}

		// TODO: Update user object with:
		// - latest activity timestamp
		// - friend-only dm flag
		// - preferred ranking
	})
}

/*
 * Login
 */

func (client *OsuClient) OnLoginReceived(
	username string,
	password string,
	clientInfo string,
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

	user, err := client.app.State.Users.ByNameCaseInsensitive(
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
	client.SetUser(user, user.PreferredMode)

	if client.Restricted(client.app.State) {
		client.Logger.Warn("Login attempt failed", "reason", "restricted")
		client.DeliverError(chio.UserBanned)
		return false
	}
	if !user.Activated {
		client.Logger.Warn("Login attempt failed", "reason", "not activated")
		client.DeliverError(chio.UserInactive)
		return false
	}

	permissions, err := client.app.State.Permissions.Resolve(user.Id)
	if err != nil {
		client.Logger.Warn("Login attempt failed", "reason", "failed to resolve permissions", "error", err)
		client.DeliverError(chio.ServerError)
		return false
	}
	if !permissions.Has("bancho.login") {
		client.Logger.Warn("Login attempt failed", "reason", "missing permission")
		client.DeliverError(chio.InvalidLogin)
		return false
	}

	if client.Info.FriendOnlyDMs == nil {
		client.Info.FriendOnlyDMs = &user.FriendOnlyDMs
	}

	client.SetRanking(user.PreferredRanking)
	client.ReloadRankings(client.app.State.Rankings)
	client.UpdateGeolocation(client.Info.DisplayCity, client.app.State.Location)

	if err := client.EnsureCountry(user, client.app.State); err != nil {
		client.Logger.Warn("Failed to populate country", "error", err)
	}
	if err := client.EnsureStats(user, client.app.State); err != nil {
		client.Logger.Warn("Failed to populate stats", "error", err)
		client.DeliverError(chio.ServerError)
		return false // can't continue without any stats!
	}

	if client.app.State.Config.BanchoMaintenance {
		const maintenanceWarning = "Bancho is currently in maintenance mode. Please check back later!"
		const maintenanceWarningStaff = "Bancho is currently in maintenance mode. Type !system maintenance off to disable it."

		if !permissions.IsModerator() {
			client.Logger.Warn("Login attempt failed", "reason", "maintenance")
			client.DeliverError(chio.ServerError, maintenanceWarning)
			return false
		}

		// Inform staff about maintenance mode
		client.DeliverAnnouncement(maintenanceWarningStaff)
	}

	tourney := client.Info.IsTournamentClient()
	tourneyAllowed := permissions.Has("bancho.tournament_client")

	if tourney && !tourneyAllowed {
		client.Logger.Warn("Login attempt failed", "reason", "no permission to use tournament client")
		client.DeliverError(chio.InvalidLogin)
		return false
	}

	if valid := client.ValidateHardware(user, permissions); !valid {
		client.Logger.Warn("Login attempt failed", "reason", "multiaccounting")
		return false
	}

	if valid, response := client.ValidateClient(permissions); !valid {
		response += " Scores submitted with this client will not be accepted."
		client.Logger.Warn("Using unverified client")
		// TODO: Send message through BanchoBot with `response`
		// client.DeliverMessage()
	}

	/*
	 * Login succeeded!
	 */

	// If we have another primary session online, we want to kick it out.
	// However, we want to let IRC & osu! sessions co-exist, as well as
	// tournament client sessions, which are individual osu! clients.
	if other, exists := client.app.Players.ByIdPrimary(client.Id()); exists && !other.IsIrc() && !tourney {
		const otherLoginWarning = "Another player has logged in to your account, from another location." +
			"Please change your password immediately, if this login was not authorized by you!"

		if cap, ok := bancho.ClientWith[capabilities.Notifications](other); ok {
			// Send user a warning before logging them out.
			cap.DeliverError(chio.InvalidLogin, otherLoginWarning)
		}

		other.Close("Other primary session logged in")
	}

	// Initialize status in redis
	if err := client.SetStatusFull(client.app.State); err != nil {
		client.Logger.Warn("Failed to store status in redis", "error", err)
	}

	// Store login in database
	ip := client.Identifier
	loginRecord := &schemas.Login{
		UserId:  user.Id,
		Ip:      &ip,
		Country: client.Country(),
		Version: client.Info.Version.String(),
	}
	client.app.Logins.Push(loginRecord)

	// Broadcast login activity
	err = client.app.State.BanchoEvents.Login(
		context.Background(),
		user, "bancho", "osu", client.Info.Version.String(),
	)
	if err != nil {
		client.Logger.Warn("Failed to submit login activity", "error", err)
	}

	// Create our spectator channel
	if client.Spectators, success = client.app.Chat.CreateSpectatorChannel(client); !success {
		client.Logger.Warn("Failed to create spectator channel")
	}

	client.loggedIn = true
	client.OnLoginSuccess()
	return true
}

func (client *OsuClient) OnLoginSuccess() {
	client.io.WriteLoginReply(client.adapter, client.Id())
	client.io.WriteLoginPermissions(client.adapter, client.Permissions())

	client.io.WriteFriendsList(client.adapter, client.FriendIds())
	client.io.WriteTitleUpdate(client.adapter, client.app.State.Config.MenuIconImage, client.app.State.Config.MenuIconUrl)

	client.io.WriteUserPresence(client.adapter, client.WithRanking(client))
	client.io.WriteUserStats(client.adapter, client.WithRanking(client))

	users := slices.Collect(client.app.Players.PrimaryWith[models.UserInfo]())
	client.DeliverUserPresence(users...)
	client.app.Players.Add(client)

	for channel := range client.app.Chat.GetChannels() {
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

	if client.Silenced(client.app.State) {
		client.io.WriteSilenceInfo(client.adapter, int32(client.SilenceRemaining().Seconds()))
	}

	// TODO: deliver all players that are in lobby
	// TODO: deliver all ref matches
}

/*
 * Packets
 */

func (client *OsuClient) OnPacketReceived(packet *chio.BanchoPacket) error {
	client.Logger.Debug("Packet received", "id", packet.Id, "data", packet.Data)
	client.LastResponse = time.Now()
	return DispatchHandler(packet, client)
}

/*
 * Misc
 */

func (client *OsuClient) EnsureCountry(user *schemas.User, app *state.State) error {
	if strings.ToUpper(user.Country) != "XX" {
		return nil
	}
	if client.Country() == "XX" {
		return errors.New("geolocation not initialized")
	}

	app.Rankings.RemoveFromCountry(user.Id, user.Country)
	user.Country = client.Country()

	_, err := app.Users.Update(user, "country")
	return err
}

func (client *OsuClient) EnsureStats(user *schemas.User, app *state.State) error {
	if len(user.Stats) == constants.ModeCount {
		return nil
	}
	if len(user.Stats) > constants.ModeCount {
		return errors.New("too many stats?") // ¯\_(ツ)_/¯
	}

	for _, requiredMode := range constants.Modes {
		stats := &schemas.Stats{
			UserId: user.Id,
			Mode:   requiredMode,
		}
		if err := app.Stats.Create(stats); err != nil {
			return err
		}
	}
	return nil
}

func (client *OsuClient) ValidateClient(permissions *permissions.Set) (bool, string) {
	if len(client.Info.Version.String()) > 25 {
		return false, "Okay bro, at least pick a reasonable version name next time."
	}

	can_bypass := client.app.State.Config.DisableClientVerification ||
		permissions.IsModerator() ||
		permissions.Has("clients.validation.bypass")

	if can_bypass {
		return true, ""
	}

	cutoff := client.app.State.Config.BanchoClientCutoff

	if cutoff > 0 && client.Info.Version.Build > cutoff {
		return false, "The version of osu! you are using is too new. Please download an older version of osu!"
	}

	valid, err := clients.IsValidChecksum(
		client.app.State,
		client.Info.Version.ToInternal(),
		client.Info.Identifier.ExecutableChecksum,
	)
	if err != nil {
		client.Logger.Warn("Failed to validate client checksum", "error", err)
	}
	if !valid {
		return false, "The version of osu! you are using has not been whitelisted. Please download a different version of osu!"
	}

	return true, ""
}

func (client *OsuClient) DistributeStats() {
	// Deliver to ourselves first
	client.DeliverStatsForced(client)

	if client.Spectators != nil {
		// Spectators require the status of a player fast
		// Otherwise the map won't start and/or the wrong map loads in
		client.Spectators.BroadcastStats(client)
	}

	// Broadcast to the clients who need stats from the server directly
	client.app.Players.BroadcastStats(client)
}

// Regular `SetStatus` function does not set the client version, hash & string
// which is why we got `SetStatusFull` that does it instead!

func (client *OsuClient) SetStatusFull(app *state.State) error {
	action := constants.ClientStatus(client.Action())
	if !action.Valid() {
		action = constants.ClientStatusUnknown
	}

	return app.BanchoUsers.Set(context.Background(), int(client.Id()), &internal.Status{
		Action:          action,
		Text:            client.Text(),
		Mods:            constants.Mods(client.Mods()),
		Mode:            constants.Mode(client.Mode()),
		BeatmapChecksum: client.BeatmapChecksum(),
		BeatmapId:       int(client.BeatmapId()),

		ClientVersion: client.Info.Version.Build,
		ClientString:  client.Info.Version.String(),
		ClientHash:    client.Info.Identifier.String(),
	})
}

func (client *OsuClient) FriendOnlyDMs() bool {
	if client.Info.FriendOnlyDMs == nil {
		return false
	}
	return *client.Info.FriendOnlyDMs
}

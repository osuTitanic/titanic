package osu

import (
	"errors"
	"fmt"
	"time"

	"github.com/Lekuruu/chio-go"
	"github.com/osuTitanic/titanic/services/anchor/internal/clients/capabilities"
	"github.com/osuTitanic/titanic/services/anchor/internal/models"
	"github.com/osuTitanic/titanic/services/anchor/internal/server"
)

/*
 * Users
 */

func (client *OsuClient) DeliverUserPresence(users ...models.UserInfo) error {
	if len(users) <= 0 {
		return nil
	}

	// Use client.WithRanking to show user with
	// requested ranking (ppv1, ppv2, score, ...)
	if len(users) == 1 {
		return client.io.WriteUserPresenceSingle(
			client.adapter,
			client.WithRanking(users[0]),
		)
	} else {
		// TODO: Limit to 512 user IDs per packet
		return client.io.WriteUserPresenceBundle(
			client.adapter,
			&userInfoList{users, client.WithRanking},
		)
	}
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
		if user.IsIrc() {
			continue
		}

		// Show user with requested ranking (ppv1, ppv2, score, ...)
		view := client.WithRanking(user)

		if err := client.io.WriteUserStats(client.adapter, view); err != nil {
			return err
		}
	}
	return nil
}

func (client *OsuClient) DeliverUserOffline(user models.UserInfo, state capabilities.QuitState) error {
	return client.io.WriteUserQuit(client.adapter, client.WithRanking(user), uint8(state))
}

func (client *OsuClient) DeliverFriends(users ...models.UserInfo) error {
	var friendIds []int32
	for _, user := range users {
		friendIds = append(friendIds, user.Id())
	}
	return client.io.WriteFriendsList(client.adapter, friendIds)
}

/*
 * Notifications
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
 * Ping
 */

func (client *OsuClient) DeliverPing() error {
	if client.Protocol == server.ProtocolTypeHttp {
		// ping packet is not useful for http clients
		// it only makes the client spam more requests to the server
		return nil
	}
	client.LastPing = time.Now()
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
 * Chat
 */

func (client *OsuClient) AllowMessage() bool {
	if client.messageLimiter == nil {
		return true
	}
	return client.messageLimiter.Allow()
}

func (client *OsuClient) DeliverMessage(msg models.Message) error {
	return client.io.WriteMessage(client.adapter, client.resolveChannelMessage(msg))
}

func (client *OsuClient) DeliverAwayNotice(msg models.Message) error {
	formatted := chio.NewMessage(
		msg.Sender(),
		fmt.Sprintf("\x01ACTION is away: %s\x01", msg.Content()),
		msg.Target(),
		msg.SenderId(),
	)
	return client.io.WriteMessage(client.adapter, formatted)
}

func (client *OsuClient) DeliverTargetSilenced(targetName string) error {
	return client.io.WriteTargetIsSilenced(client.adapter, targetName)
}

func (client *OsuClient) DeliverTargetBlocked(targetName string) error {
	return client.io.WriteUserDMsBlocked(client.adapter, targetName)
}

func (client *OsuClient) DeliverTargetFriendOnlyDMs(targetName string) error {
	return client.io.WriteUserDMsBlocked(client.adapter, targetName)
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
 * Spectator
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

package osu

import (
	"fmt"
	"slices"

	"github.com/Lekuruu/chio-go"
	"github.com/osuTitanic/titanic/internal/constants"
	"github.com/osuTitanic/titanic/internal/schemas"
	"github.com/osuTitanic/titanic/services/anchor/internal/models"
	"github.com/osuTitanic/titanic/services/anchor/internal/server"
)

func handleStatusRequest(ctx *server.Context, client *OsuClient, _ any) error {
	return client.io.WriteUserStats(client.adapter, client.WithRanking(client))
}

func handleStatusUpdate(ctx *server.Context, client *OsuClient, status chio.UserStatus) error {
	err := client.SetStatus(status, ctx.State)
	if err != nil {
		// This is most likely a redis error.
		// We want to be able to continue without the service.
		client.Logger.Warn("Failed to set status", "error", err)
	}

	// Distribute stats to all clients who need it
	client.DistributeStats(ctx)

	// TODO: Cache beatmap / pre-calculate difficulty to make score sub faster
	return nil
}

func handlePresenceRequest(ctx *server.Context, client *OsuClient, ids []int32) error {
	if len(ids) > 256 {
		client.Logger.Warn("Client requested more than 256 user presences", "count", len(ids))
		return nil
	}

	for _, id := range ids {
		if player, exists := ctx.Players.ByIdPrimary(id); exists {
			client.io.WriteUserPresence(client.adapter, client.WithRanking(player))
		}
	}
	return nil
}

func handlePresenceRequestAll(ctx *server.Context, client *OsuClient, _ any) error {
	users := slices.Collect(ctx.Players.PrimaryWith[models.UserInfo]())
	return client.DeliverUserPresence(users...)
}

func handleStatsRequest(ctx *server.Context, client *OsuClient, ids []int32) error {
	if len(ids) > 32 {
		client.Logger.Warn("Client requested more than 32 user stats", "count", len(ids))
		return nil
	}

	for _, id := range ids {
		if client.Id() == id {
			continue
		}
		if player, exists := ctx.Players.ByIdPrimary(id); exists {
			client.DeliverStatsForced(player)
		}
	}
	return nil
}

func handleReceiveUpdates(ctx *server.Context, client *OsuClient, filter int32) error {
	client.PresenceFilter = PresenceFilter(filter)

	if !client.PresenceFilter.Valid() {
		client.PresenceFilter = PresenceFilterAll
		return fmt.Errorf("invalid presence filter: %d", filter)
	}

	// TODO: Send out all users matching that presence filter
	return nil
}

func handleFriendAdd(ctx *server.Context, client *OsuClient, targetId int32) error {
	if client.Id() == targetId {
		return nil
	}
	if slices.Contains(client.FriendIds(), targetId) {
		return nil
	}

	online := ctx.Players.ByIdExists(targetId)
	if !online {
		client.Logger.Warn("Failed to add friend", "target", targetId, "error", "user is not online")
		return nil
	}

	err := ctx.State.Relationships.Create(&schemas.Relationship{
		UserId:   int(client.Id()),
		TargetId: int(targetId),
		Status:   constants.RelationshipStatusFriend,
	})
	if err != nil {
		client.Logger.Error("Failed to add friend", "target", targetId, "error", err)
	}

	client.Logger.Info("Added friend", "target", targetId)

	// TODO: Broadcast activity
	// TODO: Avoid reloading the entire user object, and only reload relationships

	client.Reload(ctx.State)
	client.io.WriteFriendsList(client.adapter, client.FriendIds())
	return nil
}

func handleFriendRemove(ctx *server.Context, client *OsuClient, targetId int32) error {
	if client.Id() == targetId {
		return nil
	}
	if !slices.Contains(client.FriendIds(), targetId) {
		return nil
	}

	online := ctx.Players.ByIdExists(targetId)
	if !online {
		client.Logger.Warn("Failed to remove friend", "target", targetId, "error", "user is not online")
		return nil
	}

	err := ctx.State.Relationships.Delete(&schemas.Relationship{
		UserId:   int(client.Id()),
		TargetId: int(targetId),
		Status:   constants.RelationshipStatusFriend,
	})
	if err != nil {
		client.Logger.Error("Failed to remove friend", "target", targetId, "error", err)
	}

	client.Logger.Info("Removed friend", "target", targetId)

	// TODO: Broadcast activity
	// TODO: Avoid reloading the entire user object, and only reload relationships

	client.Reload(ctx.State)
	client.io.WriteFriendsList(client.adapter, client.FriendIds())
	return nil
}

func init() {
	RegisterHandler(chio.OsuRequestStatusUpdate, handleStatusRequest)
	RegisterHandler(chio.OsuSendUserStatus, handleStatusUpdate)
	RegisterHandler(chio.OsuPresenceRequest, handlePresenceRequest)
	RegisterHandler(chio.OsuPresenceRequestAll, handlePresenceRequestAll)
	RegisterHandler(chio.OsuUserStatsRequest, handleStatsRequest)
	RegisterHandler(chio.OsuReceiveUpdates, handleReceiveUpdates)
	RegisterHandler(chio.OsuFriendsAdd, handleFriendAdd)
	RegisterHandler(chio.OsuFriendsRemove, handleFriendRemove)
}

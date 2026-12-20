package osu

import (
	"fmt"
	"slices"

	"github.com/Lekuruu/chio-go"
	"github.com/osuTitanic/titanic/services/anchor/internal/models"
	"github.com/osuTitanic/titanic/services/anchor/internal/server"
)

// TODO: Friends add / remove
// TODO: Receive updates / presence filter

func handleStatusRequest(ctx *server.Context, client *OsuClient, _ any) error {
	return client.io.WriteUserStats(client.adapter, client)
}

func handleStatusUpdate(ctx *server.Context, client *OsuClient, status models.UserStatus) error {
	client.ApplyStatus(status)
	client.DistributeStats(ctx)

	// TODO: Sync status with redis
	// TODO: Sync rank with redis
	// TODO: Cache beatmap / pre-calculate difficulty to make score sub faster
	return nil
}

func handlePresenceRequest(ctx *server.Context, client *OsuClient, ids []int32) error {
	for _, id := range ids {
		if player, exists := ctx.Players.ByIdPrimary(id); exists {
			client.io.WriteUserPresence(client.adapter, player)
		}
	}
	return nil
}

func handlePresenceRequestAll(ctx *server.Context, client *OsuClient, _ any) error {
	users := slices.Collect(ctx.Players.PrimaryWith[models.UserInfo]())
	return client.DeliverUserPresence(users...)
}

func handleStatsRequest(ctx *server.Context, client *OsuClient, ids []int32) error {
	for _, id := range ids {
		if client.Id() == id {
			continue
		}
		if player, exists := ctx.Players.ByIdPrimary(id); exists {
			client.io.WriteUserStats(client.adapter, player)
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

func init() {
	RegisterHandler(chio.OsuRequestStatusUpdate, handleStatusRequest)
	RegisterHandler(chio.OsuSendUserStatus, handleStatusUpdate)
	RegisterHandler(chio.OsuPresenceRequest, handlePresenceRequest)
	RegisterHandler(chio.OsuPresenceRequestAll, handlePresenceRequestAll)
	RegisterHandler(chio.OsuUserStatsRequest, handleStatsRequest)
	RegisterHandler(chio.OsuReceiveUpdates, handleReceiveUpdates)
}

package osu

import (
	"slices"

	"github.com/Lekuruu/chio-go"
	"github.com/osuTitanic/titanic/services/anchor/internal/models"
	"github.com/osuTitanic/titanic/services/anchor/internal/server"
)

// TODO: Friends add / remove
// TODO: Receive updates / presence filter
// TODO: Stats request

func handleStatusUpdate(ctx *server.Context, client *OsuClient, _ any) error {
	return client.io.WriteUserStats(client.adapter, client)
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
		if player, exists := ctx.Players.ByIdPrimary(id); exists {
			client.io.WriteUserStats(client.adapter, player)
		}
	}
	return nil
}

func init() {
	RegisterHandler(chio.OsuRequestStatusUpdate, handleStatusUpdate)
	RegisterHandler(chio.OsuPresenceRequest, handlePresenceRequest)
	RegisterHandler(chio.OsuPresenceRequestAll, handlePresenceRequestAll)
	RegisterHandler(chio.OsuUserStatsRequest, handleStatsRequest)
}

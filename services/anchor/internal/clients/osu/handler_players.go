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
// TODO: Status update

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

func init() {
	RegisterHandler(chio.OsuPresenceRequest, handlePresenceRequest)
	RegisterHandler(chio.OsuPresenceRequestAll, handlePresenceRequestAll)
}

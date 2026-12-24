package osu

import (
	"errors"

	"github.com/Lekuruu/chio-go"
	"github.com/osuTitanic/titanic/services/anchor/internal/models"
	"github.com/osuTitanic/titanic/services/anchor/internal/server"
)

func handleStartSpectating(ctx *server.Context, client *OsuClient, hostId int32) error {
	if client.Spectating != nil {
		// stop spectating first
		handleStopSpectating(ctx, client, nil)
	}

	spectators := ctx.Chat.GetSpectatorChannel(hostId)
	if spectators == nil {
		client.Logger.Warn("Failed to start spectating", "error", "no spectator channel found")
		return nil
	}

	client.Spectating = spectators.Host
	spectators.Add(client)
	return nil
}

func handleStopSpectating(ctx *server.Context, client *OsuClient, _ any) error {
	if client.Spectating == nil {
		client.Logger.Warn("Failed to stop spectating", "error", "user is not spectating")
		return nil
	}

	spectators := ctx.Chat.GetSpectatorChannel(client.Spectating.Id())
	if spectators == nil {
		client.Logger.Warn("Failed to stop spectating", "error", "no spectator channel found")
		return nil
	}

	spectators.Remove(client, false)
	client.Spectating = nil
	return nil
}

func handleCantSpectate(ctx *server.Context, client *OsuClient, _ any) error {
	if client.Spectating == nil {
		client.Logger.Warn("Failed to handle 'CantSpectate'", "error", "user is not spectating")
		return nil
	}

	spectators := ctx.Chat.GetSpectatorChannel(client.Spectating.Id())
	if spectators == nil {
		client.Logger.Warn("Failed to handle 'CantSpectate'", "error", "no spectator channel found")
		return nil
	}

	spectators.BroadcastSpectatorCantSpectate(client)
	return nil
}

func handleSpectateFrames(ctx *server.Context, client *OsuClient, bundle models.ReplayFrameBundle) error {
	if client.Spectators == nil {
		return errors.New("spectator channel not initialized")
	}
	client.Spectators.SendFrames(bundle)
	return nil
}

func init() {
	RegisterHandler(chio.OsuStartSpectating, handleStartSpectating)
	RegisterHandler(chio.OsuStopSpectating, handleStopSpectating)
	RegisterHandler(chio.OsuCantSpectate, handleCantSpectate)
	RegisterHandler(chio.OsuSpectateFrames, handleSpectateFrames)
}

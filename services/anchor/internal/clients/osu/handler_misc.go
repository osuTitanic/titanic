package osu

import (
	"github.com/Lekuruu/chio-go"
	"github.com/osuTitanic/titanic/services/anchor/internal/server"
)

// TODO: Pong
// TODO: Error report
// TODO: Change friend-only DMs
// TODO: Beatmap info

func handleExit(_ *server.Context, client *OsuClient, updating bool) error {
	if updating {
		client.Close("Updating")
	} else {
		client.Close("Exited")
	}
	return nil
}

func init() {
	RegisterHandler(chio.OsuExit, handleExit)
}

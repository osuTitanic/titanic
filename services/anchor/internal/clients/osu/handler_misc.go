package osu

import (
	"time"

	"github.com/Lekuruu/chio-go"
	"github.com/osuTitanic/titanic/services/anchor/internal/server"
)

// TODO: Change friend-only DMs
// TODO: Beatmap info

func handlePong(_ *server.Context, client *OsuClient, _ any) error {
	client.LastPong = time.Now()
	return nil
}

func handleExit(_ *server.Context, client *OsuClient, updating bool) error {
	if updating {
		client.Close("Updating")
	} else {
		client.Close("Exited")
	}
	return nil
}

func handleErrorReport(_ *server.Context, client *OsuClient, report string) error {
	client.Logger.Warn("Error report", "report", report)
	return nil
}

func init() {
	RegisterHandler(chio.OsuPong, handlePong)
	RegisterHandler(chio.OsuExit, handleExit)
	RegisterHandler(chio.OsuErrorReport, handleErrorReport)
}

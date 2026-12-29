package tasks

import (
	"log/slog"

	"github.com/osuTitanic/titanic/services/anchor/internal/clients/bancho"
	"github.com/osuTitanic/titanic/services/anchor/internal/clients/capabilities"
	"github.com/osuTitanic/titanic/services/anchor/internal/server"
)

type PingTarget interface {
	bancho.Client
	capabilities.Ping
}

func Ping(ctx *server.AppContext, logger *slog.Logger) error {
	for _, client := range ctx.Players.With[PingTarget]() {
		if client.HasTimedOut() {
			client.Close("Timed out")
			continue
		}
		if client.RequiresPing() {
			client.DeliverPing()
		}
	}
	return nil
}

package osu

import (
	"net/http"

	"github.com/osuTitanic/titanic/services/anchor/internal/server"
)

func HandlePollingConnection(ctx *server.Context) {
	headers, exists := ctx.Resolve[http.Header]("headers")
	if !exists {
		panic("this should never happen")
	}

	// HTTP clients always include a special osu-token header with each request
	// If this header is missing, it means the client wants to log in
	token := headers.Get("osu-token")
	if token == "" {
		onLogin(ctx)
		return
	}

	onRequest(token, ctx)
}

func onLogin(ctx *server.Context) { /* TODO */ }

func onRequest(token string, ctx *server.Context) { /* TODO */ }

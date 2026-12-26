package osu

import (
	"bufio"
	"errors"
	"io"
	"math"
	"net"
	"net/http"
	"strconv"
	"time"

	"github.com/Lekuruu/chio-go"
	"github.com/osuTitanic/titanic/services/anchor/internal/clients/bancho"
	"github.com/osuTitanic/titanic/services/anchor/internal/server"
)

// defaultOsuClient is used to write restart packets
var defaultOsuClient = chio.GetClient(math.MaxInt)

func HandlePollingConnection(ctx *server.Context) {
	token, _ := ctx.Resolve[string]("token")

	// If no session token was sent, the client wants to log in
	if token == "" {
		onLogin(ctx)
		return
	}

	// Otherwise we just handle packets
	onRequest(token, ctx)
}

func onLogin(ctx *server.Context) {
	client := NewOsuClient(ctx)
	scanner := bufio.NewScanner(ctx.Adapter)

	scanner.Scan()
	username := scanner.Text()

	scanner.Scan()
	password := scanner.Text()

	scanner.Scan()
	clientInfo := scanner.Text()

	if err := scanner.Err(); err != nil {
		client.Logger.Error("Failed to read login data", "err", err)
		return
	}

	success := client.OnLoginReceived(
		username,
		password,
		clientInfo,
	)
	if !success {
		client.close()
		return
	}
	if client.io == nil {
		client.Logger.Error("Client io interface is nil, can't continue!")
		client.close()
		return
	}

	if responseHeaders, ok := ctx.Resolve[http.Header]("headers"); ok {
		responseHeaders.Set("cho-token", string(client.Session()))
		responseHeaders.Set("cho-protocol", strconv.Itoa(client.io.ProtocolVersion))
	}
}

func onRequest(token string, ctx *server.Context) {
	session := bancho.SessionId(token)
	base, exists := ctx.Players.BySession(session)
	client, ok := base.(*OsuClient)

	if !exists || !ok {
		defaultOsuClient.WriteRestart(ctx.Adapter, 0) // <- tell client to reconnect immediately
		ctx.Adapter.Close()
		return
	}

	client.LastResponse = time.Now()

	for {
		packet, err := client.io.ReadPacket(ctx.Adapter)
		if errors.Is(err, io.EOF) {
			return
		}
		if errors.Is(err, net.ErrClosed) {
			return
		}
		if err != nil {
			client.Logger.Error("Failed to read packet", "err", err)
			return
		}

		if err := client.OnPacketReceived(packet); err != nil {
			client.Logger.Error("Failed to handle packet", "err", err)
			// TODO: Send server error
		}
	}
}

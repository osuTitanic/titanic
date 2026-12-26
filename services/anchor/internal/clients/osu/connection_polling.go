package osu

import (
	"bufio"
	"errors"
	"io"
	"math"
	"net"
	"time"

	"github.com/Lekuruu/chio-go"
	"github.com/osuTitanic/titanic/services/anchor/internal/server"
)

// defaultOsuClient is used to write restart packets
var defaultOsuClient = chio.GetClient(math.MaxInt)

func HandlePollingConnection(ctx *server.Context) {
	// If no session id was sent by the client, the client wants to log in
	if ctx.SessionId == "" {
		onLogin(ctx)
		return
	}

	// Otherwise we just handle packets
	onRequest(ctx)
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

	ctx.SessionId = client.Session()
	ctx.ProtocolVersion = client.io.ProtocolVersion
}

func onRequest(ctx *server.Context) {
	base, exists := ctx.Players.BySession(ctx.SessionId)
	client, ok := base.(*OsuClient)

	adapterMismatch := exists && ok && client.adapter != ctx.Adapter
	if adapterMismatch {
		client.Close("Session adapter closed")
	}

	if !exists || !ok || adapterMismatch {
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

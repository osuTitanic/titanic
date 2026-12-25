package osu

import (
	"bufio"
	"errors"
	"io"
	"log/slog"
	"net"

	"github.com/osuTitanic/titanic/services/anchor/internal/server"
)

func HandleConnection(adapter io.ReadWriteCloser, protocol server.ProtocolType, identifier string, ctx *server.Context) {
	client := OsuClient{
		Logger:         slog.Default().With("component", identifier),
		Identifier:     identifier,
		PresenceFilter: PresenceFilterAll,
		Protocol:       protocol,
	}
	client.adapter = adapter
	defer client.adapter.Close()
	defer client.close(ctx)

	scanner := bufio.NewScanner(adapter)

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
		ctx,
	)
	if !success {
		return
	}
	if client.io == nil {
		client.Logger.Error("Client io interface is nil, can't continue!")
		return
	}

	for {
		packet, err := client.io.ReadPacket(adapter)
		isDisconnect := errors.Is(err, io.EOF) || errors.Is(err, net.ErrClosed)

		if isDisconnect {
			// Client disconnected
			// client.close(...) defer from above will handle the cleanup
			return
		}
		if err != nil {
			client.Logger.Error("Failed to read packet", "err", err)
			return
		}

		err = client.OnPacketReceived(packet, ctx)
		if err != nil {
			client.Logger.Error("Failed to handle packet", "err", err)
			// TODO: Send server error
		}
	}
}

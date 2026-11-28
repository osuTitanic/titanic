package main

import (
	"bufio"
	"io"
	"log/slog"
	"os"

	"github.com/osuTitanic/titanic/services/anchor/internal/server"
)

func main() {
	tcp := server.NewTcpServer("echo server", func(adapter io.ReadWriteCloser, identifier string) {
		slog.Info(
			"connection handled",
			"identifier", identifier,
		)

		for {
			reader := bufio.NewReader(adapter)
			message, err := reader.ReadString('\n')
			if err != nil {
				slog.Warn("read error", "err", err)
				return
			}

			slog.Info("message received", "msg", message)
			adapter.Write([]byte("echo: " + message))
		}
	})

	err := tcp.Serve(":8080")
	if err != nil {
		slog.Error("failed to serve", "err", "err")
		os.Exit(1)
	}
}

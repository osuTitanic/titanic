package server

import (
	"errors"
	"log/slog"
	"net"
	"strings"

	"github.com/osuTitanic/titanic/services/anchor/internal/server/queue"
)

type TcpServer[C any] struct {
	handler        ConnectionHandler[C]
	logger         *slog.Logger
	contextFactory func() C
}

func NewTcpServer[C any](name string, handler ConnectionHandler[C], contextFactory func() C) *TcpServer[C] {
	return &TcpServer[C]{
		logger:         slog.Default().With("component", name),
		handler:        handler,
		contextFactory: contextFactory,
	}
}

func (s *TcpServer[C]) SetConnectionHandler(handler ConnectionHandler[C]) {
	if handler == nil {
		panic("handler is nil")
	}
	s.handler = handler
}

func (s *TcpServer[C]) Serve(bind string) error {
	if s.handler == nil {
		return errors.New("connection handler not set")
	}

	listener, err := net.Listen("tcp", bind)
	if err != nil {
		return err
	}
	defer listener.Close()

	s.logger.Info(
		"Listening for connections",
		"bind", bind,
	)

	for {
		conn, err := listener.Accept()
		if err != nil {
			s.logger.Error("failed to accept connection", "error", err)
			continue
		}

		go func() {
			adapter := queue.NewTcpAdapter(conn)
			defer adapter.Close()

			// <ip>:<port> -> <ip>
			identifier, _, _ := strings.Cut(conn.RemoteAddr().String(), ":")

			// Run connection handler
			s.handler(adapter, ProtocolTypeTcp, identifier, s.contextFactory())
		}()
	}
}

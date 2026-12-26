package server

import (
	"errors"
	"log/slog"
	"net"
	"strings"

	"github.com/osuTitanic/titanic/services/anchor/internal/server/queue"
)

type TcpServer struct {
	handler        ConnectionHandler[*Context]
	logger         *slog.Logger
	contextFactory ContextFactory
}

func NewTcpServer(name string, handler ConnectionHandler[*Context], contextFactory ContextFactory) Server {
	return &TcpServer{
		logger:         slog.Default().With("component", name),
		handler:        handler,
		contextFactory: contextFactory,
	}
}

func (s *TcpServer) SetConnectionHandler(handler ConnectionHandler[*Context]) {
	if handler == nil {
		panic("handler is nil")
	}
	s.handler = handler
}

func (s *TcpServer) Serve(bind string) error {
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
			adapter := queue.NewStreamingAdapter(conn)
			defer adapter.Close()

			// <ip>:<port> -> <ip>
			identifier, _, _ := strings.Cut(conn.RemoteAddr().String(), ":")

			// Create our connection context
			context := s.contextFactory()
			context.Adapter = adapter
			context.Identifier = identifier
			context.Protocol = ProtocolTypeTcp

			// Run connection handler
			s.handler(context)
		}()
	}
}

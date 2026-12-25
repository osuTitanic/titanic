package server

import (
	"errors"
	"log/slog"
	"net"
	"strings"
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

		// TODO: Allow each server to use a shared worker pool.
		//		 No idea if that is more efficient. Would have to benchmark.
		go func() {
			defer conn.Close()

			// <ip>:<port> -> <ip>
			identifier, _, _ := strings.Cut(conn.RemoteAddr().String(), ":")

			// Run connection handler
			s.handler(conn, ProtocolTypeTcp, identifier, s.contextFactory())
		}()
	}
}

// TODO: We currently write directly to net.Conn, which could turn out to be
// 		 a big performance issue, since one slow connection could slow down
// 		 everything else when doing e.g. broadcasts.
// 		 Not sure yet how to address this, but I'm sure there's some projects
// 		 out there that have dealt with this issue already.

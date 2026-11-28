package server

import (
	"errors"
	"log/slog"
	"net"
)

type TcpServer struct {
	handler ConnectionHandler
	logger  *slog.Logger
}

func NewTcpServer(name string, handler ConnectionHandler) *TcpServer {
	return &TcpServer{
		logger:  slog.Default().With("component", name),
		handler: handler,
	}
}

func (s *TcpServer) SetConnectionHandler(handler ConnectionHandler) {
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

		// TODO: Allow each server to use a shared worker pool.
		//		 No idea if that is more efficient. Would have to benchmark.
		go func() {
			defer conn.Close()
			s.handler(conn, conn.RemoteAddr().String())
		}()
	}
}

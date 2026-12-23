package server

import (
	"io"
)

type Server[C any] interface {
	// Serve starts the server and listens for incoming
	// connections on the specified bind address.
	Serve(bind string) error

	// SetConnectionHandler assigns a function for handling connections
	// which is going to be called in a go routine.
	// The adapter is closed automatically after the handler returns.
	SetConnectionHandler(handler ConnectionHandler[C])
}

// ConnectionHandler is a function that handles the lifespan of a connection.
// The identifier is usually the remote IP address of the client, but generally
// defines a unique identifier for the connection.
type ConnectionHandler[C any] func(adapter io.ReadWriteCloser, protocol ProtocolType, identifier string, ctx C)

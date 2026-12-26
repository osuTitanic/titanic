package server

import (
	"io"

	"github.com/osuTitanic/titanic/internal/state"
	"github.com/osuTitanic/titanic/services/anchor/internal/chat"
	"github.com/osuTitanic/titanic/services/anchor/internal/clients/bancho"
	"github.com/osuTitanic/titanic/services/anchor/internal/players"
)

type ContextFactory func() *Context

// Context combines app state with connection state
type Context struct {
	*AppContext
	ConnectionContext
}

// AppContext contains application state
type AppContext struct {
	Bot     bancho.Client
	State   *state.State
	Chat    *chat.ChatService
	Players *players.PlayerService
}

// ConnectionContext contains per-connection (or per-request) state
type ConnectionContext struct {
	Adapter    io.ReadWriteCloser
	Protocol   ProtocolType
	Identifier string

	properties map[string]any // could be e.g. http headers
}

func (context *ConnectionContext) Set(name string, value any) {
	if context.properties == nil {
		context.properties = make(map[string]any)
	}
	context.properties[name] = value
}

func (context *ConnectionContext) Resolve[T any](name string) (result T, exists bool) {
	item, ok := context.properties[name]
	if !ok {
		return result, false
	}

	result, ok = item.(T)
	if !ok {
		return result, false
	}

	return result, true
}

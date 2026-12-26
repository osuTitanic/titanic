package server

import (
	"io"

	"github.com/osuTitanic/titanic/internal/state"
	"github.com/osuTitanic/titanic/services/anchor/internal/chat"
	"github.com/osuTitanic/titanic/services/anchor/internal/clients/bancho"
	"github.com/osuTitanic/titanic/services/anchor/internal/players"
)

type ContextFactory func() *Context

type Context struct {
	// Connection State

	Adapter    io.ReadWriteCloser
	Protocol   ProtocolType
	Identifier string

	properties map[string]any // could be e.g. http headers

	// Application State

	Bot     bancho.Client
	State   *state.State
	Chat    *chat.ChatService
	Players *players.PlayerService
}

func (context *Context) Set(name string, value any) {
	if context.properties == nil {
		context.properties = make(map[string]any)
	}
	context.properties[name] = value
}

func (context *Context) Resolve[T any](name string) (result T, exists bool) {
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

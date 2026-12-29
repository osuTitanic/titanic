package server

import (
	"io"

	"github.com/osuTitanic/titanic/internal/batcher"
	"github.com/osuTitanic/titanic/internal/schemas"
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
	Logins  *batcher.Batcher[*schemas.Login]
}

// ConnectionContext contains per-connection (or per-request) state
type ConnectionContext struct {
	Adapter         io.ReadWriteCloser
	Protocol        ProtocolType
	Identifier      string
	SessionId       bancho.SessionId
	ProtocolVersion int
}

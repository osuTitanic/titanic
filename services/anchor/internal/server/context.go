package server

import (
	"io"

	"github.com/osuTitanic/titanic/internal/batcher"
	"github.com/osuTitanic/titanic/internal/schemas"
	"github.com/osuTitanic/titanic/internal/state"
	"github.com/osuTitanic/titanic/services/anchor/internal/bot"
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

// ConnectionContext contains per-connection (or per-request) state
type ConnectionContext struct {
	Adapter         io.ReadWriteCloser
	Protocol        ProtocolType
	Identifier      string
	SessionId       bancho.SessionId
	ProtocolVersion int
}

// AppContext contains application state
type AppContext struct {
	Bot     *bot.BanchoBot
	State   *state.State
	Chat    *chat.ChatService
	Players *players.PlayerService
	Logins  *batcher.Batcher[*schemas.Login]
}

func (ctx *AppContext) Close() {
	if ctx.State != nil {
		ctx.State.Close()
	}
	if ctx.Chat != nil {
		ctx.Chat.Close()
	}
	if ctx.Logins != nil {
		ctx.Logins.Close()
	}
}

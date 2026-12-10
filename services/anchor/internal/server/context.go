package server

import (
	"github.com/osuTitanic/titanic/internal/state"
	"github.com/osuTitanic/titanic/services/anchor/internal/chat"
	"github.com/osuTitanic/titanic/services/anchor/internal/clients/bancho"
)

type Context struct {
	Bot   bancho.Client
	State *state.State
	Chat  *chat.ChatService
}

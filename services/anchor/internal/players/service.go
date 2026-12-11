package players

import (
	"iter"
	"log/slog"

	"github.com/osuTitanic/titanic/services/anchor/internal/clients/bancho"
)

type PlayerService struct {
	sessions *bancho.SessionCollection[bancho.Client]
	logger   *slog.Logger
}

func NewPlayerService() *PlayerService {
	return &PlayerService{
		sessions: bancho.NewSessionCollection[bancho.Client](),
		logger:   slog.Default().With("component", "PlayerService"),
	}
}

func (service *PlayerService) Add(user bancho.Client) bool {
	// TODO: let all users know that a player has joined
	return service.sessions.Add(user)
}

func (service *PlayerService) Remove(session bancho.SessionId) bool {
	// TODO: let all users know that this user quit (or remains in irc)
	return service.sessions.Remove(session)
}

func (service *PlayerService) BySession(session bancho.SessionId) (bancho.Client, bool) {
	return service.sessions.BySession(session)
}

func (service *PlayerService) ById(id int32) iter.Seq[bancho.Client] {
	return service.sessions.ById(id)
}

func (service *PlayerService) ByName(name string) iter.Seq[bancho.Client] {
	return service.sessions.ByName(name)
}

func (service *PlayerService) All() iter.Seq[bancho.Client] {
	return service.sessions.Iter()
}

func (service *PlayerService) With[E any]() iter.Seq[E] {
	return service.sessions.With[E]()
}

// TODO: add a way to iterate over all "primary" sessions

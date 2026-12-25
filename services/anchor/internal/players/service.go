package players

import (
	"iter"
	"log/slog"
	"slices"

	"github.com/osuTitanic/titanic/services/anchor/internal/clients/bancho"
	"github.com/osuTitanic/titanic/services/anchor/internal/clients/capabilities"
	"github.com/osuTitanic/titanic/services/anchor/internal/models"
)

type PlayerService struct {
	sessions  *bancho.SessionCollection[bancho.Client]
	primaries map[int32]bancho.SessionId // map of primary sessions for each user
	logger    *slog.Logger
}

func NewPlayerService() *PlayerService {
	return &PlayerService{
		sessions:  bancho.NewSessionCollection[bancho.Client](),
		logger:    slog.Default().With("component", "PlayerService"),
		primaries: make(map[int32]bancho.SessionId),
	}
}

func (service *PlayerService) Add(client bancho.Client) bool {
	if !service.sessions.Add(client) {
		return false
	}

	// Update the primary session of the user
	service.updatePrimary(client)

	// Let all users know that a client has joined
	service.broadcastPresence(client)

	return true
}

func (service *PlayerService) Remove(session bancho.SessionId) bool {
	removed, exists := service.sessions.BySession(session)
	if !exists {
		return false
	}
	userId := removed.Id()

	if !service.sessions.Remove(session) {
		return false
	}

	// Let all users know that this user quit (or remains in irc)
	defer service.broadcastQuit(removed)

	// Remove the primary session, if that one has just quit
	if service.primaries[userId] != session {
		return true // non-primary session was removed, we're good
	}
	delete(service.primaries, userId)

	// Now that we have removed the primary session,
	// we have to select a fallback session, if it exists
	service.selectPrimary(userId)

	return true
}

func (service *PlayerService) BySession(session bancho.SessionId) (bancho.Client, bool) {
	return service.sessions.BySession(session)
}

func (service *PlayerService) ById(id int32) iter.Seq[bancho.Client] {
	return service.sessions.ById(id)
}

func (service *PlayerService) ByIdPrimary(id int32) (bancho.Client, bool) {
	client, exists := service.primaries[id]
	if !exists {
		return nil, false
	}
	return service.BySession(client)
}

func (service *PlayerService) ByIdExists(id int32) bool {
	return service.sessions.ByIdExists(id)
}

func (service *PlayerService) ByName(name string) iter.Seq[bancho.Client] {
	return service.sessions.ByName(name)
}

func (service *PlayerService) ByNameExists(name string) bool {
	return service.sessions.ByNameExists(name)
}

func (service *PlayerService) All() iter.Seq[bancho.Client] {
	return service.sessions.Iter()
}

func (service *PlayerService) With[E any]() iter.Seq[E] {
	return service.sessions.With[E]()
}

func (service *PlayerService) Primary() iter.Seq[bancho.Client] {
	clients := make([]bancho.Client, 0, len(service.primaries))

	for _, session := range service.primaries {
		client, exists := service.sessions.BySession(session)
		if exists {
			clients = append(clients, client)
		}
	}

	return slices.Values(clients)
}

func (service *PlayerService) PrimaryWith[E any]() iter.Seq[E] {
	return func(yield func(E) bool) {
		for client := range service.Primary() {
			typed, ok := any(client).(E)
			if !ok {
				continue
			}
			if !yield(typed) {
				return
			}
		}
	}
}

/* Broadcasts */

func (service *PlayerService) BroadcastStats(target models.UserInfo) {
	for user := range service.With[capabilities.Stats]() {
		user.DeliverStats(target)
	}
}

func (service *PlayerService) broadcastPresence(target models.UserInfo) {
	for user := range service.With[capabilities.Presence]() {
		user.DeliverUserPresence(target)
	}
}

func (service *PlayerService) broadcastQuit(target models.UserInfo) {
	_, primaryExists := service.ByIdPrimary(target.Id())
	secondaryExists := service.ByIdExists(target.Id())

	state := capabilities.QuitStateGone

	if primaryExists {
		state = capabilities.QuitStatePrimaryRemaining
	} else if secondaryExists {
		state = capabilities.QuitStateSecondaryRemaining
	}

	for user := range service.With[capabilities.Presence]() {
		user.DeliverUserOffline(target, state)
	}
}

/* Primary Session Handling */

// For some operations throughout bancho, we need to have a "primary" user session.
// A user may log in with IRC and osu! at the same time, but one of those clients always takes priority.

func (service *PlayerService) selectPrimary(userId int32) {
	for candidate := range service.sessions.ById(userId) {
		currentSession, exists := service.primaries[userId]
		if !exists {
			// New primary found, let's see if it will stay the primary
			service.primaries[userId] = candidate.Session()
			continue
		}

		current, _ := service.sessions.BySession(currentSession)
		if preferred(candidate, current) {
			// New new primary found. wow! you are even more special than the previous guy
			service.primaries[userId] = candidate.Session()
		}
	}
}

func (service *PlayerService) updatePrimary(client bancho.Client) bool {
	if client.IsIrc() {
		// IRC clients should not be "primary".. i think..?
		return false
	}

	currentSession, exists := service.primaries[client.Id()]
	if !exists {
		service.primaries[client.Id()] = client.Session()
		return true
	}

	current, exists := service.sessions.BySession(currentSession)
	if !exists || preferred(client, current) {
		service.primaries[client.Id()] = client.Session()
		return true
	}
	return false
}

func preferred(candidate, current bancho.Client) bool {
	if candidate.IsIrc() != current.IsIrc() {
		return !candidate.IsIrc()
	}
	return candidate.Session() > current.Session()
}

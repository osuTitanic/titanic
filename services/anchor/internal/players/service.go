package players

import (
	"iter"
	"log/slog"
	"slices"
	"sync"

	"github.com/osuTitanic/titanic/services/anchor/internal/clients/bancho"
	"github.com/osuTitanic/titanic/services/anchor/internal/clients/capabilities"
	"github.com/osuTitanic/titanic/services/anchor/internal/models"
)

type PlayerService struct {
	mu sync.RWMutex

	sessions  *bancho.SessionCollection[bancho.Client]
	primaries map[int32]bancho.Client // map of primary sessions for each user
	logger    *slog.Logger
}

func NewPlayerService() *PlayerService {
	return &PlayerService{
		sessions:  bancho.NewSessionCollection[bancho.Client](),
		logger:    slog.Default().With("component", "PlayerService"),
		primaries: make(map[int32]bancho.Client),
	}
}

func (service *PlayerService) Add(client bancho.Client) bool {
	service.mu.Lock()
	if !service.sessions.Add(client) {
		service.mu.Unlock()
		return false
	}

	// Update the primary session of the user
	isPrimary := service.updatePrimary(client)
	service.mu.Unlock()

	// Check if we found a new primary session
	if isPrimary {
		// If yes, let all users know that a client has joined
		service.broadcastPresence(client)
	}

	return true
}

func (service *PlayerService) Remove(session bancho.SessionId) bool {
	service.mu.Lock()

	removed, exists := service.sessions.BySession(session)
	if !exists {
		service.mu.Unlock()
		return false
	}
	userId := removed.Id()

	if !service.sessions.Remove(session) {
		service.mu.Unlock()
		return false
	}

	// Remove the primary session, if that one has just quit
	if primary, exists := service.primaries[userId]; exists && primary.Session() == session {
		delete(service.primaries, userId)

		// Now that we have removed the primary session,
		// we have to select a fallback session, if it exists
		service.selectPrimary(userId)
	}
	service.mu.Unlock()

	// Let all users know that this user quit (or remains in irc)
	service.broadcastQuit(removed)

	return true
}

func (service *PlayerService) BySession(session bancho.SessionId) (bancho.Client, bool) {
	return service.sessions.BySession(session)
}

func (service *PlayerService) ById(id int32) iter.Seq[bancho.Client] {
	return service.sessions.ById(id)
}

func (service *PlayerService) ByIdPrimary(id int32) (bancho.Client, bool) {
	service.mu.RLock()
	client, exists := service.primaries[id]
	service.mu.RUnlock()
	return client, exists
}

func (service *PlayerService) ByIdsPrimary(ids []int32) iter.Seq[bancho.Client] {
	if len(ids) == 0 {
		return slices.Values[[]bancho.Client](nil)
	}

	service.mu.RLock()
	clients := make([]bancho.Client, 0, len(ids))
	for _, id := range ids {
		if client, exists := service.primaries[id]; exists {
			clients = append(clients, client)
		}
	}
	service.mu.RUnlock()

	return slices.Values(clients)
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
	service.mu.RLock()
	defer service.mu.RUnlock()

	clients := make([]bancho.Client, 0, len(service.primaries))
	for _, client := range service.primaries {
		clients = append(clients, client)
	}

	return slices.Values(clients)
}

func (service *PlayerService) PrimaryWith[E any]() iter.Seq[E] {
	service.mu.RLock()
	defer service.mu.RUnlock()

	clients := make([]E, 0, len(service.primaries))
	for _, client := range service.primaries {
		if typed, ok := any(client).(E); ok {
			clients = append(clients, typed)
		}
	}

	return slices.Values(clients)
}

/* Broadcasts */

func (service *PlayerService) BroadcastStats(target models.UserInfo) {
	for user := range service.With[capabilities.Stats]() {
		user.DeliverStats(target)
	}
	// TODO: Create a smaller subset of users who are required to receive stats
	// 	     Since not all clients need to receive stats, it's redundant to iterate over all players
}

func (service *PlayerService) broadcastPresence(target models.UserInfo) {
	for user := range service.With[capabilities.Presence]() {
		user.DeliverUserPresence(target)
	}
}

func (service *PlayerService) broadcastQuit(target models.UserInfo) {
	existing, exists := service.ByIdPrimary(target.Id())
	state := capabilities.QuitStateGone

	if exists {
		// We call IRC clients "secondary" here, which is not really
		// true since they can also be a primary session but you get the idea
		if existing.IsIrc() {
			state = capabilities.QuitStateSecondaryRemaining
		} else {
			state = capabilities.QuitStatePrimaryRemaining
		}
	}

	for user := range service.With[capabilities.Presence]() {
		user.DeliverUserOffline(target, state)
	}
}

/* Primary Session Handling */

// For some operations throughout bancho, we need to have a "primary" user session.
// A user may log in with IRC and osu! at the same time, but one of those clients always takes priority.

func (service *PlayerService) selectPrimary(userId int32) {
	var best bancho.Client

	for candidate := range service.sessions.ById(userId) {
		if preferred(candidate, best) {
			best = candidate
		}
	}

	if best != nil {
		service.primaries[userId] = best
	}
}

func (service *PlayerService) updatePrimary(client bancho.Client) bool {
	current, exists := service.primaries[client.Id()]
	if !exists || preferred(client, current) {
		service.primaries[client.Id()] = client
		return true
	}
	return false
}

func preferred(candidate, current bancho.Client) bool {
	if current == nil {
		return true
	}
	if candidate.IsIrc() != current.IsIrc() {
		return !candidate.IsIrc()
	}
	return candidate.Session() > current.Session()
}

package bancho

import (
	"iter"
	"slices"
	"sync"
	"sync/atomic"
)

type SessionId uint64 // surely we'll never run out of those

var sessionCounter atomic.Uint64

func NewSessionId() SessionId {
	return SessionId(sessionCounter.Add(1))
}

type SessionCollection[T Client] struct {
	mu sync.RWMutex

	bySession map[SessionId]T
	byUserId  map[int32]map[SessionId]T
	byName    map[string]int32
}

func NewSessionCollection[T Client]() *SessionCollection[T] {
	return &SessionCollection[T]{
		bySession: make(map[SessionId]T),
		byUserId:  make(map[int32]map[SessionId]T),
		byName:    make(map[string]int32),
	}
}

func (collection *SessionCollection[T]) TotalSessions() int {
	collection.mu.RLock()
	defer collection.mu.RUnlock()

	return len(collection.bySession)
}

func (collection *SessionCollection[T]) TotalUsers() int {
	collection.mu.RLock()
	defer collection.mu.RUnlock()

	return len(collection.byUserId)
}

func (collection *SessionCollection[T]) Add(client T) bool {
	id := client.Id()
	name := client.Name()
	sessionId := client.Session()

	collection.mu.Lock()
	defer collection.mu.Unlock()

	if _, exists := collection.bySession[sessionId]; exists {
		return false
	}

	if existingId, exists := collection.byName[name]; exists && existingId != id {
		return false
	}

	sessions := collection.byUserId[id]
	if sessions == nil {
		sessions = make(map[SessionId]T)
		collection.byUserId[id] = sessions
	}

	sessions[sessionId] = client
	collection.bySession[sessionId] = client
	collection.byName[name] = id
	return true
}

func (collection *SessionCollection[T]) Remove(session SessionId) bool {
	collection.mu.Lock()
	defer collection.mu.Unlock()

	client, exists := collection.bySession[session]
	if !exists {
		return false
	}

	id := client.Id()
	name := client.Name()
	sessions := collection.byUserId[id]

	delete(collection.bySession, session)
	delete(sessions, session)

	if len(sessions) == 0 {
		delete(collection.byUserId, id)
		delete(collection.byName, name)
	}

	return true
}

func (collection *SessionCollection[T]) Clear() {
	collection.mu.Lock()
	defer collection.mu.Unlock()

	clear(collection.bySession)
	clear(collection.byUserId)
	clear(collection.byName)
}

func (collection *SessionCollection[T]) BySession(session SessionId) (T, bool) {
	collection.mu.RLock()
	defer collection.mu.RUnlock()

	client, exists := collection.bySession[session]
	return client, exists
}

func (collection *SessionCollection[T]) ById(id int32) iter.Seq[T] {
	collection.mu.RLock()
	defer collection.mu.RUnlock()

	return slices.Values(snapshot(collection.byUserId[id]))
}

func (collection *SessionCollection[T]) ByIdExists(id int32) bool {
	collection.mu.RLock()
	defer collection.mu.RUnlock()

	_, ok := collection.byUserId[id]
	return ok
}

func (collection *SessionCollection[T]) ByName(name string) iter.Seq[T] {
	collection.mu.RLock()
	defer collection.mu.RUnlock()

	userId, exists := collection.byName[name]
	if !exists {
		return slices.Values[[]T](nil)
	}

	return slices.Values(snapshot(collection.byUserId[userId]))
}

func (collection *SessionCollection[T]) ByNameExists(name string) bool {
	collection.mu.RLock()
	defer collection.mu.RUnlock()

	_, ok := collection.byName[name]
	return ok
}

func (collection *SessionCollection[T]) Iter() iter.Seq[T] {
	collection.mu.RLock()
	defer collection.mu.RUnlock()

	return slices.Values(snapshot(collection.bySession))
}

func (collection *SessionCollection[T]) With[E any](skip ...SessionId) iter.Seq[E] {
	collection.mu.RLock()
	defer collection.mu.RUnlock()

	return slices.Values(snapshotFunc(collection.bySession, func(sessionId SessionId, session T) (E, bool) {
		var zero E

		if len(skip) > 0 && slices.Contains(skip, sessionId) {
			return zero, false
		}

		typed, ok := any(session).(E)
		return typed, ok
	}))
}

// Helper functions to create snapshots of our maps

func snapshot[K comparable, V any](m map[K]V) []V {
	if len(m) == 0 {
		return nil
	}

	values := make([]V, 0, len(m))
	for _, value := range m {
		values = append(values, value)
	}
	return values
}

func snapshotFunc[K comparable, V any, R any](m map[K]V, filter func(K, V) (R, bool)) []R {
	if len(m) == 0 {
		return nil
	}

	values := make([]R, 0, len(m))
	for key, value := range m {
		if mapped, ok := filter(key, value); ok {
			values = append(values, mapped)
		}
	}
	return values
}

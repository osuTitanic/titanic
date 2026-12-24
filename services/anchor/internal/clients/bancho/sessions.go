package bancho

import (
	"iter"
	"maps"
	"slices"
	"sync/atomic"
)

type SessionId uint64 // surely we'll never run out of those

var sessionCounter atomic.Uint64

func NewSessionId() SessionId {
	return SessionId(sessionCounter.Add(1))
}

type SessionCollection[T Client] struct {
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
	return len(collection.bySession)
}

func (collection *SessionCollection[T]) TotalUsers() int {
	return len(collection.byUserId)
}

func (collection *SessionCollection[T]) Add(client T) bool {
	sessionId := client.Session()

	if _, exists := collection.bySession[sessionId]; exists {
		return false
	}

	id := client.Id()
	name := client.Name()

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
	clear(collection.bySession)
	clear(collection.byUserId)
	clear(collection.byName)
}

func (collection *SessionCollection[T]) BySession(session SessionId) (T, bool) {
	client, exists := collection.bySession[session]
	return client, exists
}

func (collection *SessionCollection[T]) ById(id int32) iter.Seq[T] {
	return func(yield func(T) bool) {
		for _, client := range collection.byUserId[id] {
			if !yield(client) {
				return
			}
		}
	}
}

func (collection *SessionCollection[T]) ByIdExists(id int32) bool {
	_, ok := collection.byUserId[id]
	return ok
}

func (collection *SessionCollection[T]) ByName(name string) iter.Seq[T] {
	return func(yield func(T) bool) {
		userId, exists := collection.byName[name]
		if !exists {
			return
		}

		collection.ById(userId)(yield)
	}
}

func (collection *SessionCollection[T]) ByNameExists(name string) bool {
	_, ok := collection.byName[name]
	return ok
}

func (collection *SessionCollection[T]) Iter() iter.Seq[T] {
	return maps.Values(collection.bySession)
}

func (collection *SessionCollection[T]) With[E any](skip ...SessionId) iter.Seq[E] {
	return func(yield func(E) bool) {
		for session := range collection.Iter() {
			if slices.Contains(skip, session.Session()) {
				continue
			}

			typed, ok := any(session).(E)
			if !ok {
				continue
			}
			if !yield(typed) {
				return
			}
		}
	}
}

package osu

type PresenceFilter uint8

const (
	PresenceFilterNone    PresenceFilter = 0
	PresenceFilterAll     PresenceFilter = 1
	PresenceFilterFriends PresenceFilter = 2
)

func (filter PresenceFilter) Valid() bool {
	return filter >= PresenceFilterNone && filter <= PresenceFilterFriends
}

package bancho

import (
	"github.com/osuTitanic/titanic/internal/constants"
	"github.com/osuTitanic/titanic/internal/schemas"
)

/*
 * Info
 */

func (client *ClientBase) Id() int32 {
	if client.user == nil {
		return -1
	}
	return int32(client.user.Id)
}

func (client *ClientBase) Name() string {
	if client.user == nil {
		return ""
	}
	return client.user.Name
}

func (client *ClientBase) Session() SessionId {
	client.sessionOnce.Do(func() {
		client.sessionId = NewSessionId()
	})
	return client.sessionId
}

/*
 * Presence
 */

func (client *ClientBase) IsIrc() bool {
	return false
}

func (client *ClientBase) Permissions() (permissions uint8) {
	if client.cachedPermissions != nil {
		return *client.cachedPermissions
	}
	for _, group := range client.user.Groups {
		if group.Group.BanchoPermissions == nil {
			continue
		}
		permissions |= uint8(*group.Group.BanchoPermissions)
	}
	client.cachedPermissions = &permissions
	return permissions
}

func (client *ClientBase) Timezone() int8 {
	return client.timezone
}

func (client *ClientBase) Country() string {
	return client.country
}

func (client *ClientBase) CountryIndex() uint8 {
	if client.cachedCountryIndex != nil {
		return *client.cachedCountryIndex
	}
	result := uint8(constants.GetCountryIndexFromCode(client.Country()))
	client.cachedCountryIndex = &result
	return result
}

func (client *ClientBase) City() string {
	return client.city
}

func (client *ClientBase) Longitude() float32 {
	return client.longitude
}

func (client *ClientBase) Latitude() float32 {
	return client.latitude
}

/*
 * Stats
 */

func (client *ClientBase) CurrentStats() *schemas.Stats {
	if len(client.stats) < constants.ModeCount {
		return nil
	}
	if client.statusMode > constants.ModeCount-1 {
		return nil
	}
	return client.stats[client.statusMode]
}

func (client *ClientBase) RankFor(ranking constants.RankingType) int32 {
	rankings := client.rankings.Load()
	if rankings == nil {
		return 0
	}

	if rank, ok := (*rankings)[ranking]; ok {
		return int32(rank)
	}
	return 0
}

func (client *ClientBase) Rank() int32 {
	stats := client.CurrentStats()
	if stats == nil {
		return 0
	}
	return int32(stats.Rank)
}

func (client *ClientBase) RankedScore() uint64 {
	stats := client.CurrentStats()
	if stats == nil {
		return 0
	}
	return uint64(stats.Rscore)
}

func (client *ClientBase) TotalScore() uint64 {
	stats := client.CurrentStats()
	if stats == nil {
		return 0
	}
	return uint64(stats.Tscore)
}

func (client *ClientBase) Accuracy() float64 {
	stats := client.CurrentStats()
	if stats == nil {
		return 0
	}
	return stats.Acc
}

func (client *ClientBase) Playcount() int32 {
	stats := client.CurrentStats()
	if stats == nil {
		return 0
	}
	return int32(stats.Playcount)
}

func (client *ClientBase) PP() uint16 {
	stats := client.CurrentStats()
	if stats == nil {
		return 0
	}
	return uint16(stats.PP)
}

/*
 * Status
 */

func (client *ClientBase) Action() uint8 {
	return client.statusAction
}

func (client *ClientBase) Text() string {
	return client.statusText
}

func (client *ClientBase) Mods() uint32 {
	if !client.statusMods.Valid() {
		return 0
	}
	return uint32(client.statusMods)
}

func (client *ClientBase) Mode() uint8 {
	if !client.statusMode.Valid() {
		return 0
	}
	return uint8(client.statusMode)
}

func (client *ClientBase) BeatmapChecksum() string {
	return client.statusBeatmapChecksum
}

func (client *ClientBase) BeatmapId() int32 {
	return client.statusBeatmapId
}

func (client *ClientBase) UpdateStats() bool {
	// TODO: required for chio to tell older clients if they should update stats
	// 		 stats only update on score submission, and deck will send us an event
	// 		 that could set this user's "update stats" boolean to true until every
	// 		 user has received that update. we'll see if that will work.
	return false
}

func (client *ClientBase) AwayMessage() string {
	return client.awayMessage
}

func (client *ClientBase) SetAwayMessage(msg string) {
	client.awayMessage = msg

	if msg == "" {
		clear(client.awayViewed)
	}
}

func (client *ClientBase) ConsumeAwayMessage(target int32) bool {
	if client.awayViewed == nil {
		client.awayViewed = make(map[int32]bool)
	}

	hasSeen, ok := client.awayViewed[target]
	hasSeen = ok && hasSeen

	if !hasSeen {
		client.awayViewed[target] = true
		return true
	}

	return false
}

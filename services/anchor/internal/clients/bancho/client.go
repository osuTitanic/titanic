package bancho

import (
	"log/slog"

	"github.com/osuTitanic/titanic/internal/constants"
	"github.com/osuTitanic/titanic/internal/rankings"
	"github.com/osuTitanic/titanic/internal/schemas"
	"github.com/osuTitanic/titanic/internal/state"
	"github.com/osuTitanic/titanic/services/anchor/internal/models"
)

type Client interface {
	Id() int32
	Name() string
	Session() SessionId
	Close(reason string) error

	models.UserPresence
	models.UserStatus
	models.UserStats

	SetStatus(models.UserStatus)
	// ...

	// Different capabilities will be attached to each client based on what the protocol can offer
	// such as capabilities.Chat for IRC clients, or capabilities.Spectator for osu! clients
}

func ClientWith[T any](client Client) (T, bool) {
	capability, ok := client.(T)
	return capability, ok
}

type ClientBase struct {
	Client

	Identifier string
	Logger     *slog.Logger

	sessionId SessionId
	user      *schemas.User
	stats     [constants.ModeCount]*schemas.Stats
	rankings  map[constants.RankingType]int

	timezone  int8
	country   string // 2-letter country code
	city      string // only populated if client enabled it
	longitude float32
	latitude  float32

	statusAction          uint8
	statusText            string
	statusMods            constants.Mods
	statusMode            constants.Mode
	statusBeatmapChecksum string
	statusBeatmapId       int32
}

func (client *ClientBase) Reload(app *state.State) error {
	user, err := app.Users.ById(
		int(client.Id()),
		"Stats",
		"Groups",
		"Groups.Group",
		"Relationships",
	)
	if err != nil {
		return err
	}
	client.SetUser(user, client.CurrentStats().Mode)
	return client.ReloadRankings(app.Rankings)
}

func (client *ClientBase) ReloadRankings(service *rankings.RankingsService) error {
	if client.user == nil {
		return nil
	}

	mode := constants.Mode(client.Mode())
	country := client.user.Country

	keys := []string{
		service.RankingKey(mode, "performance", nil),
		service.RankingKey(mode, "performance", &country),
		service.RankingKey(mode, "ppv1", nil),
		service.RankingKey(mode, "rscore", nil),
		service.RankingKey(mode, "tscore", nil),
		service.RankingKey(mode, "clears", nil),
		service.RankingKey(mode, "leader", nil),
	}

	values, err := service.RanksByKeys(keys, int(client.Id()))
	if err != nil {
		return err
	}

	client.rankings = map[constants.RankingType]int{
		constants.RankingTypeGlobal:      values[0],
		constants.RankingTypePerformance: values[0],
		constants.RankingTypeCountry:     values[1],
		constants.RankingTypePPv1:        values[2],
		constants.RankingTypeRankedScore: values[3],
		constants.RankingTypeTotalScore:  values[4],
		constants.RankingTypeClears:      values[5],
		constants.RankingTypeLeader:      values[6],
	}
	return nil
}

func (client *ClientBase) SetUser(user *schemas.User, mode constants.Mode) {
	if user == nil {
		panic("user is nil")
	}
	client.user = user
	client.statusMode = mode
	client.Logger = slog.Default().With("component", user.Name)

	if len(user.Stats) != constants.ModeCount {
		return
	}
	client.stats = [4]*schemas.Stats(user.Stats)
}

func (client *ClientBase) Close(reason string) error {
	// this is just a stub. actual closure should be overwritten by implementations.
	client.Logger.Debug("Connection closed", "reason", reason)
	return nil
}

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
	if client.sessionId == 0 {
		client.sessionId = NewSessionId()
	}
	return client.sessionId
}

/*
 * Presence
 */

func (client *ClientBase) IsIrc() bool {
	return false
}

func (client *ClientBase) Permissions() (permissions uint8) {
	for _, group := range client.user.Groups {
		if group.Group.BanchoPermissions == nil {
			continue
		}
		permissions |= uint8(*group.Group.BanchoPermissions)
	}
	return permissions
}

func (client *ClientBase) Timezone() int8 {
	return client.timezone
}

func (client *ClientBase) Country() string {
	return client.country
}

func (client *ClientBase) CountryIndex() uint8 {
	return uint8(constants.GetCountryIndexFromCode(client.Country()))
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

func (client *ClientBase) SetStatus(status models.UserStatus) {
	// modeChanged := client.Mode() != status.Mode()
	client.statusAction = status.Action()
	client.statusText = status.Text()
	client.statusMods = constants.Mods(status.Mods())
	client.statusMode = constants.Mode(status.Mode())
	client.statusBeatmapChecksum = status.BeatmapChecksum()
	client.statusBeatmapId = status.BeatmapId()
}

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

/*
 * Friends
 */

func (client *ClientBase) FriendIds() []int32 {
	if client.user == nil {
		return []int32{}
	}

	result := make([]int32, len(client.user.Relationships))
	for _, entry := range client.user.Relationships {
		if entry.Status != constants.RelationshipStatusFriend {
			continue
		}
		result = append(result, int32(entry.TargetId))
	}
	return result
}

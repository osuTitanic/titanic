package bancho

import (
	"context"
	"errors"
	"log/slog"
	"sync"
	"sync/atomic"
	"time"

	internal "github.com/osuTitanic/titanic/internal/bancho"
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

	// Close closes the client's connection & cleans up any left behind state
	Close(reason string) error

	models.UserPresence
	models.UserStatus
	models.UserStats

	// AwayMessage returns the current /away message that the user has set, empty if unset
	AwayMessage() string
	SetAwayMessage(string)
	ConsumeAwayMessage(int32) bool

	// SetRanking sets the preferred ranking type that the user wants to see in-game
	SetRanking(constants.RankingType)

	// WithRanking returns the given user with the preferred ranking type of the user
	WithRanking(models.UserInfo) models.UserInfo

	FriendIds() []int32
	BlockedIds() []int32
	IsFriend(int32) bool
	IsBlocked(int32) bool
	FriendOnlyDMs() bool

	Silenced(app *state.State) bool
	Silence(app *state.State, reason string, duration time.Duration) (time.Time, error)
	Unsilence(app *state.State, expired bool) error
	SilenceRemaining() time.Duration

	Restrict(app *state.State, reason string, duration *time.Duration, autoban bool) error
	Unrestrict(app *state.State, restoreScores bool) error
	Restricted(app *state.State) bool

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

	sessionId   SessionId
	sessionOnce sync.Once

	infringementMu sync.Mutex // ensure that only one infringement action can be done at a time

	user  *schemas.User
	stats [constants.ModeCount]*schemas.Stats

	cachedCountryIndex *uint8
	cachedPermissions  *uint8

	ranking  constants.RankingType
	rankings atomic.Pointer[map[constants.RankingType]int]

	timezone  int8
	country   string // 2-letter country code
	city      string // only populated if client enabled it
	longitude float32
	latitude  float32

	awayMessage string
	awayViewed  map[int32]bool // everyone who has seen the away message

	statusAction          uint8
	statusText            string
	statusMods            constants.Mods
	statusMode            constants.Mode
	statusBeatmapChecksum string
	statusBeatmapId       int32
}

func (client *ClientBase) Close(reason string) error {
	// this is just a stub. actual closure should be overwritten by implementations.
	client.Logger.Debug("Connection closed", "reason", reason)
	return nil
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
	if user == nil {
		return errors.New("user not found")
	}
	client.SetUser(user, client.statusMode)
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

	rankings := map[constants.RankingType]int{
		constants.RankingTypeGlobal:      values[0],
		constants.RankingTypePerformance: values[0],
		constants.RankingTypeCountry:     values[1],
		constants.RankingTypePPv1:        values[2],
		constants.RankingTypeRankedScore: values[3],
		constants.RankingTypeTotalScore:  values[4],
		constants.RankingTypeClears:      values[5],
		constants.RankingTypeLeader:      values[6],
	}
	client.rankings.Store(&rankings)
	return nil
}

func (client *ClientBase) SetUser(user *schemas.User, mode constants.Mode) {
	if user == nil {
		panic("user is nil")
	}
	client.user = user
	client.statusMode = mode
	client.Logger = slog.Default().With("component", user.Name)

	// Recompute permissions
	client.cachedPermissions = nil
	client.Permissions()

	if len(user.Stats) != constants.ModeCount {
		return
	}
	client.stats = [4]*schemas.Stats(user.Stats)
}

func (client *ClientBase) SetStatus(status models.UserStatus, app *state.State) error {
	// modeChanged := client.Mode() != status.Mode()
	client.statusAction = status.Action()
	client.statusText = status.Text()
	client.statusMods = constants.Mods(status.Mods())
	client.statusMode = constants.Mode(status.Mode())
	client.statusBeatmapChecksum = status.BeatmapChecksum()
	client.statusBeatmapId = status.BeatmapId()

	if client.user == nil {
		return nil
	}
	if app == nil {
		return nil
	}

	action := constants.ClientStatus(client.Action())
	if !action.Valid() {
		action = constants.ClientStatusUnknown
	}

	return app.BanchoUsers.Set(context.Background(), int(client.Id()), &internal.Status{
		Action:          action,
		Text:            client.Text(),
		Mods:            constants.Mods(client.Mods()),
		Mode:            constants.Mode(client.Mode()),
		BeatmapChecksum: client.BeatmapChecksum(),
		BeatmapId:       int(client.BeatmapId()),
	})
}

func (client *ClientBase) ClearStatus(app *state.State) error {
	client.statusAction = uint8(constants.ClientStatusUnknown)
	client.statusText = ""
	client.statusMods = 0
	client.statusMode = 0
	client.statusBeatmapChecksum = ""
	client.statusBeatmapId = 0

	if app == nil {
		return nil
	}
	return app.BanchoUsers.Delete(context.Background(), int(client.Id()))
}

func (client *ClientBase) FriendIds() []int32 {
	if client.user == nil {
		return []int32{}
	}

	result := make([]int32, 0, len(client.user.Relationships))
	for _, entry := range client.user.Relationships {
		if entry.Status != constants.RelationshipStatusFriend {
			continue
		}
		result = append(result, int32(entry.TargetId))
	}
	return result
}

func (client *ClientBase) BlockedIds() []int32 {
	if client.user == nil {
		return []int32{}
	}

	result := make([]int32, 0, len(client.user.Relationships))
	for _, entry := range client.user.Relationships {
		if entry.Status != constants.RelationshipStatusFoe {
			continue
		}
		result = append(result, int32(entry.TargetId))
	}
	return result
}

func (client *ClientBase) IsFriend(targetId int32) bool {
	if client.user == nil {
		return false
	}

	for _, entry := range client.user.Relationships {
		if entry.Status != constants.RelationshipStatusFriend {
			continue
		}
		if targetId == int32(entry.TargetId) {
			return true
		}
	}
	return false
}

func (client *ClientBase) IsBlocked(targetId int32) bool {
	if client.user == nil {
		return false
	}

	for _, entry := range client.user.Relationships {
		if entry.Status != constants.RelationshipStatusFoe {
			continue
		}
		if targetId == int32(entry.TargetId) {
			return true
		}
	}
	return false
}

func (client *ClientBase) FriendOnlyDMs() bool {
	if client.user == nil {
		return false
	}
	return client.user.FriendOnlyDMs
}

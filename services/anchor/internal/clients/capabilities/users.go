package capabilities

import (
	"github.com/osuTitanic/titanic/services/anchor/internal/models"
)

type QuitState uint8

const (
	QuitStateGone QuitState = iota
	QuitStatePrimaryRemaining
	QuitStateSecondaryRemaining
)

type Presence interface {
	DeliverUserPresence(...models.UserInfo) error
	DeliverUserOffline(models.UserInfo, QuitState) error
}

type Stats interface {
	DeliverStats(...models.UserInfo) error
	DeliverStatsForced(...models.UserInfo) error
}

type Friends interface {
	DeliverFriends(...models.UserInfo) error
}

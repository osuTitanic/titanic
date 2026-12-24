package capabilities

import (
	"github.com/osuTitanic/titanic/services/anchor/internal/models"
)

type Presence interface {
	DeliverUserPresence(...models.UserInfo) error
	DeliverUserOffline(models.UserInfo) error
}

type Stats interface {
	DeliverStats(...models.UserInfo) error
	DeliverStatsForced(...models.UserInfo) error
}

type Friends interface {
	DeliverFriends(...models.UserInfo) error
}

package capabilities

import (
	"time"

	"github.com/osuTitanic/titanic/services/anchor/internal/models"
)

type Presence interface {
	DeliverUserPresence(models.UserInfo) error
	DeliverUserPresences([]models.UserInfo) error
	DeliverUserOffline(models.UserInfo) error
}

type Stats interface {
	DeliverStats(models.UserInfo) error
}

type Friends interface {
	DeliverFriends([]models.UserInfo) error
}

type Notifications interface {
	DeliverAnnouncement(string) error
	DeliverRestartNotice(time.Duration) error
	DeliverInfringementDuration(time.Duration) error
	DeliverError(int32, string) error
}

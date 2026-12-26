package capabilities

import (
	"time"
)

type Notifications interface {
	DeliverAnnouncement(string) error
	DeliverRestartNotice(time.Duration) error
	DeliverInfringementDuration(time.Duration) error
	DeliverError(int32, ...string) error
}

type Ping interface {
	DeliverPing() error
	RequiresPing() bool
	HasTimedOut() bool
}

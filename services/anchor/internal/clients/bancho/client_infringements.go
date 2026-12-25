package bancho

import (
	"time"

	"github.com/osuTitanic/titanic/internal/constants"
	"github.com/osuTitanic/titanic/internal/state"
)

func (client *ClientBase) Silence(reason string, duration time.Duration) time.Time {
	return time.Now() // TODO
}

func (client *ClientBase) Unsilence(expired bool) {
	// TODO
}

func (client *ClientBase) Silenced() bool {
	if client.user == nil {
		return false
	}
	if client.user.SilenceEnd == nil {
		return false
	}

	end := *client.user.SilenceEnd
	expired := time.Until(end) < 0

	if expired {
		client.Unsilence(true)
		return false
	}

	return true
}

func (client *ClientBase) SilenceRemaining() time.Duration {
	if client.user == nil {
		return time.Duration(0)
	}
	if client.user.SilenceEnd == nil {
		return time.Duration(0)
	}

	remaining := time.Until(*client.user.SilenceEnd)
	if remaining < 0 {
		return time.Duration(0)
	}

	return remaining
}

func (client *ClientBase) Restrict(reason string, duration *time.Duration) {
	// TODO
}

func (client *ClientBase) Unrestrict() {
	// TODO
}

func (client *ClientBase) Restricted(app *state.State) bool {
	if client.user == nil {
		return false
	}
	if !client.user.Restricted {
		return false
	}

	remaining, err := app.Infringements.RemainingByAction(
		int(client.Id()),
		constants.InfringementActionRestrict,
	)
	if err != nil {
		client.Logger.Warn("Failed to check for infringements", "error", err)
		return true // assume that user is still restricted anyway
	}

	if remaining <= 0 {
		client.Unrestrict()
		return false
	}

	return true
}

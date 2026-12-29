package bancho

import (
	"errors"
	"time"

	"github.com/osuTitanic/titanic/internal/constants"
	"github.com/osuTitanic/titanic/internal/infringements"
	"github.com/osuTitanic/titanic/internal/state"
	"github.com/osuTitanic/titanic/services/anchor/internal/clients/capabilities"
)

func (client *ClientBase) Silence(app *state.State, reason string, duration time.Duration) (until time.Time, err error) {
	if app == nil {
		return time.Time{}, errors.New("app is nil")
	}

	client.infringementMu.Lock()
	defer client.infringementMu.Unlock()

	if _, err := infringements.SilenceUser(app, client.user, duration, reason); err != nil {
		return until, err
	}
	client.Reload(app)

	if client.user.SilenceEnd == nil {
		return until, nil
	}
	if cap, ok := ClientWith[capabilities.Notifications](client); ok {
		cap.DeliverInfringementDuration(duration)
	}

	return *client.user.SilenceEnd, nil
}

func (client *ClientBase) Unsilence(app *state.State, expired bool) error {
	if app == nil {
		return errors.New("app is nil")
	}

	client.infringementMu.Lock()
	defer client.infringementMu.Unlock()

	if err := infringements.UnsilenceUser(app, client.user, expired); err != nil {
		return err
	}
	if cap, ok := ClientWith[capabilities.Notifications](client); ok {
		cap.DeliverInfringementDuration(0)
	}

	client.Reload(app)
	return nil
}

func (client *ClientBase) Silenced(app *state.State) bool {
	if app == nil {
		return false
	}
	if client.user == nil {
		return false
	}
	if client.user.SilenceEnd == nil {
		return false
	}

	end := *client.user.SilenceEnd
	expired := time.Until(end) < 0

	if expired {
		if err := client.Unsilence(app, true); err != nil {
			client.Logger.Warn("Failed to unsilence user", "error", err)
		}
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

func (client *ClientBase) Restrict(app *state.State, reason string, duration *time.Duration, autoban bool) error {
	if app == nil {
		return errors.New("app is nil")
	}

	client.infringementMu.Lock()
	defer client.infringementMu.Unlock()

	var until *time.Time
	if duration != nil {
		until = new(time.Now().Add(*duration))
	}

	if _, err := infringements.RestrictUser(app, client.user, reason, until, autoban); err != nil {
		return err
	}
	if cap, ok := ClientWith[capabilities.Notifications](client); ok && duration != nil {
		cap.DeliverInfringementDuration(*duration)
	}

	client.Reload(app)
	return nil
}

func (client *ClientBase) Unrestrict(app *state.State, restoreScores bool) error {
	if app == nil {
		return errors.New("app is nil")
	}

	client.infringementMu.Lock()
	defer client.infringementMu.Unlock()

	if err := infringements.UnrestrictUser(app, client.user, restoreScores); err != nil {
		return err
	}
	if cap, ok := ClientWith[capabilities.Notifications](client); ok {
		cap.DeliverInfringementDuration(0)
	}

	client.Reload(app)
	return nil
}

func (client *ClientBase) Restricted(app *state.State) bool {
	if app == nil {
		return false
	}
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
		if err := client.Unrestrict(app, false); err != nil {
			client.Logger.Warn("Failed to unrestrict user", "error", err)
		}
		return false
	}

	return true
}

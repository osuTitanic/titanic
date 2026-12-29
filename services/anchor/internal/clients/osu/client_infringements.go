package osu

import (
	"time"

	"github.com/osuTitanic/titanic/internal/state"
)

func (client *OsuClient) Silence(app *state.State, reason string, duration time.Duration) (time.Time, error) {
	until, err := client.ClientBase.Silence(app, reason, duration)
	if err != nil {
		return until, err
	}
	if err := client.DeliverInfringementDuration(client.SilenceRemaining()); err != nil {
		client.Logger.Warn("Failed to deliver silence duration", "error", err)
	}
	return until, nil
}

func (client *OsuClient) Unsilence(app *state.State, expired bool) error {
	if err := client.ClientBase.Unsilence(app, expired); err != nil {
		return err
	}
	if err := client.DeliverInfringementDuration(0); err != nil {
		client.Logger.Warn("Failed to deliver unsilence", "error", err)
	}
	return nil
}

func (client *OsuClient) Restrict(app *state.State, reason string, duration *time.Duration, autoban bool) error {
	if err := client.ClientBase.Restrict(app, reason, duration, autoban); err != nil {
		return err
	}
	if duration == nil {
		return nil
	}
	if err := client.DeliverInfringementDuration(*duration); err != nil {
		client.Logger.Warn("Failed to deliver restriction duration", "error", err)
	}
	return nil
}

func (client *OsuClient) Unrestrict(app *state.State, restoreScores bool) error {
	if err := client.ClientBase.Unrestrict(app, restoreScores); err != nil {
		return err
	}
	if err := client.DeliverInfringementDuration(0); err != nil {
		client.Logger.Warn("Failed to deliver unrestriction", "error", err)
	}
	return nil
}

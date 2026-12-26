package infringements

import (
	"errors"
	"fmt"
	"time"

	"github.com/osuTitanic/titanic/internal/constants"
	"github.com/osuTitanic/titanic/internal/schemas"
	"github.com/osuTitanic/titanic/internal/state"
)

// RestrictUser restricts a user (permanently if until is nil).
func RestrictUser(
	app *state.State,
	user *schemas.User,
	reason string,
	until *time.Time,
	autoban bool,
) (*schemas.Infringement, error) {
	if user == nil {
		return nil, errors.New("infringements: user is nil")
	}

	record := &schemas.Infringement{
		UserId:      user.Id,
		Action:      constants.InfringementActionRestrict,
		Length:      until,
		IsPermanent: until == nil,
		Description: optionalReason(reason),
	}
	user.Restricted = true

	err := app.DatabaseTransaction(func(repos *state.Repositories) error {
		if _, err := repos.Users.Update(user, "restricted"); err != nil {
			return fmt.Errorf("infringements: mark user restricted: %w", err)
		}

		// Remove from default groups (will revoke most actions on titanic)
		if err := repos.Groups.DeleteEntryByUser(user.Id, constants.GroupSupporter); err != nil {
			return fmt.Errorf("infringements: remove supporter group: %w", err)
		}
		if err := repos.Groups.DeleteEntryByUser(user.Id, constants.GroupPlayers); err != nil {
			return fmt.Errorf("infringements: remove players group: %w", err)
		}

		// Set all hwid entries to be banned
		if _, err := repos.Clients.UpdateBannedByUserId(user.Id, true); err != nil {
			return fmt.Errorf("infringements: ban user hardware: %w", err)
		}

		if err := repos.Infringements.Create(record); err != nil {
			return fmt.Errorf("infringements: create restriction record: %w", err)
		}

		// Reset stats & hide scores
		if _, err := repos.Stats.ResetRanksByUserId(user.Id); err != nil {
			return fmt.Errorf("infringements: reset user ranks: %w", err)
		}
		if _, err := repos.Scores.SetHiddenByUserId(user.Id, true); err != nil {
			return fmt.Errorf("infringements: hide user scores: %w", err)
		}

		return nil
	})
	if err != nil {
		return nil, err
	}

	// Remove user from all rankings
	if err := app.Rankings.Remove(user.Id, user.Country); err != nil {
		app.Logger.Warn("Failed to remove restricted user from rankings", "user_id", user.Id, "error", err)
	}

	// Notify staff
	title := "User restricted"
	action := "restricted"

	if autoban {
		title = "User auto-restricted"
		action = "auto-restricted"
	}

	lengthValue := "Permanent"
	if until != nil {
		lengthValue = fmt.Sprintf("<t:%d:R>", until.Unix())
	}

	embed := newEmbed(
		title,
		fmt.Sprintf("%s was %s.", formatUserLink(app, user), action),
		0xED4245,
	)
	embed.AddField("User ID", fmt.Sprintf("`%d`", user.Id), true)
	embed.AddField("Length", lengthValue, true)
	if desc := record.DescriptionText(); desc != "" {
		embed.AddField("Reason", desc, false)
	}
	notifyOfficer(app, embed)
	return record, nil
}

// UnrestrictUser removes a user's restriction.
func UnrestrictUser(
	app *state.State,
	user *schemas.User,
	restoreScores bool,
) error {
	if user == nil {
		return errors.New("infringements: user is nil")
	}
	if !user.Restricted {
		return nil
	}
	user.Restricted = false

	var restoredStats []*schemas.Stats

	err := app.DatabaseTransaction(func(repos *state.Repositories) error {
		if _, err := repos.Users.Update(user, "restricted"); err != nil {
			return fmt.Errorf("infringements: unmark user restricted: %w", err)
		}

		// Restore default groups
		if err := repos.Groups.EnsureEntry(user.Id, constants.GroupSupporter); err != nil {
			return fmt.Errorf("infringements: restore supporter group: %w", err)
		}
		if err := repos.Groups.EnsureEntry(user.Id, constants.GroupPlayers); err != nil {
			return fmt.Errorf("infringements: restore players group: %w", err)
		}

		// Mark hwid entires as no longer banned
		if _, err := repos.Clients.UpdateBannedByUserId(user.Id, false); err != nil {
			return fmt.Errorf("infringements: unban user hardware: %w", err)
		}

		if !restoreScores {
			// Not restoring the scores -> wipe them
			if _, err := repos.Stats.DeleteByUserId(user.Id); err != nil {
				return fmt.Errorf("infringements: delete user stats: %w", err)
			}
			return nil
		}

		// Otherwise, un-hide the scores
		if _, err := repos.Scores.SetHiddenByUserId(user.Id, false); err != nil {
			return fmt.Errorf("infringements: restore user scores: %w", err)
		}

		stats, err := repos.Stats.ManyByUserId(user.Id)
		if err != nil {
			return fmt.Errorf("infringements: fetch user stats: %w", err)
		}
		restoredStats = stats
		return nil
	})
	if err != nil {
		return err
	}

	if !restoreScores {
		// Scores have been wiped -> nuke user from rankings
		if err := app.Rankings.Remove(user.Id, user.Country); err != nil {
			app.Logger.Warn(
				"Failed to clear user from rankings",
				"user_id", user.Id, "error", err,
			)
		}
	} else {
		// Scores have been restored -> index user in all rankings once again
		for _, userStats := range restoredStats {
			if err := app.Rankings.Update(userStats, user.Country); err != nil {
				app.Logger.Warn(
					"Failed to restore user rankings",
					"user_id", user.Id, "mode", userStats.Mode, "error", err,
				)
			}
		}
	}

	// Notify staff
	embed := newEmbed(
		"User unrestricted",
		fmt.Sprintf("%s was unrestricted.", formatUserLink(app, user)),
		0x57F287,
	)
	embed.AddField("User ID", fmt.Sprintf("`%d`", user.Id), true)
	embed.AddField("Scores Restored", fmt.Sprintf("`%t`", restoreScores), true)
	notifyOfficer(app, embed)
	return nil
}

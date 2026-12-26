package infringements

import (
	"errors"
	"fmt"
	"time"

	"github.com/osuTitanic/titanic/internal/constants"
	"github.com/osuTitanic/titanic/internal/schemas"
	"github.com/osuTitanic/titanic/internal/state"
)

// SilenceUser silences a user for the given duration
// and extends it if one already exists.
func SilenceUser(
	app *state.State,
	user *schemas.User,
	duration time.Duration,
	reason string,
) (*schemas.Infringement, error) {
	if user == nil {
		return nil, errors.New("infringements: user is nil")
	}
	if duration <= 0 {
		return nil, errors.New("infringements: duration must be positive")
	}

	now := time.Now()
	silenceEnd := now.Add(duration)

	if user.SilenceEnd != nil && user.SilenceEnd.After(now) {
		// Extend the current silence period
		silenceEnd = user.SilenceEnd.Add(duration)
	}
	user.SilenceEnd = &silenceEnd

	recordLength := now.Add(duration)
	record := &schemas.Infringement{
		UserId:      user.Id,
		Action:      constants.InfringementActionSilence,
		Length:      &recordLength,
		IsPermanent: false,
		Description: optionalReason(reason),
	}

	err := app.DatabaseTransaction(func(repos *state.Repositories) error {
		if _, err := repos.Users.Update(user, "silence_end"); err != nil {
			return fmt.Errorf("infringements: update user silence_end: %w", err)
		}
		if err := repos.Infringements.Create(record); err != nil {
			return fmt.Errorf("infringements: create silence record: %w", err)
		}

		// Avoid duplicate rows when extending a silence (i.e. delete old rows first)
		if err := repos.Permissions.DeleteManyUserPermissions(user.Id, RejectedPermissionsForSilenced); err != nil {
			return fmt.Errorf("infringements: clear existing silence permissions: %w", err)
		}
		// Reject a list of actions, such as sending messages or creating forum topics
		if err := repos.Permissions.CreateManyUserPermissions(user.Id, RejectedPermissionsForSilenced, true); err != nil {
			return fmt.Errorf("infringements: create silence permissions: %w", err)
		}

		return nil
	})
	if err != nil {
		return nil, err
	}

	// Notify staff
	embed := newEmbed(
		"User silenced",
		fmt.Sprintf("%s was silenced.", formatUserLink(app, user)),
		0xFFA500,
	)
	embed.AddField("User ID", fmt.Sprintf("`%d`", user.Id), true)
	embed.AddField("Duration", duration.Round(time.Second).String(), true)
	embed.AddField("Expires", fmt.Sprintf("<t:%d:R>", silenceEnd.Unix()), true)
	if desc := record.DescriptionText(); desc != "" {
		embed.AddField("Reason", desc, false)
	}
	notifyOfficer(app, embed)
	return record, nil
}

// UnsilenceUser clears a user's silence.
func UnsilenceUser(
	app *state.State,
	user *schemas.User,
	expired bool,
) error {
	if user == nil {
		return errors.New("infringements: user is nil")
	}
	if user.SilenceEnd == nil {
		return nil
	}
	user.SilenceEnd = nil

	err := app.DatabaseTransaction(func(repos *state.Repositories) error {
		if _, err := repos.Users.Update(user, "silence_end"); err != nil {
			return fmt.Errorf("infringements: clear user silence_end: %w", err)
		}

		// Restore previously rejected permissions
		if err := repos.Permissions.DeleteManyUserPermissions(user.Id, RejectedPermissionsForSilenced); err != nil {
			return fmt.Errorf("infringements: remove silence permissions: %w", err)
		}

		if expired {
			return nil
		}

		// Delete old infringement record (only if the unsilence was caused by a moderator)
		infringement, err := repos.Infringements.RecentByAction(
			user.Id,
			constants.InfringementActionSilence,
		)
		if err != nil {
			return fmt.Errorf("infringements: fetch recent silence record: %w", err)
		}
		if infringement != nil {
			if err := repos.Infringements.Delete(infringement); err != nil {
				return fmt.Errorf("infringements: delete silence record: %w", err)
			}
		}

		return nil
	})
	if err != nil {
		return err
	}

	if !expired {
		// Notify staff
		embed := newEmbed(
			"User unsilenced",
			fmt.Sprintf("%s was unsilenced.", formatUserLink(app, user)),
			0x57F287,
		)
		embed.AddField("User ID", fmt.Sprintf("`%d`", user.Id), true)
		notifyOfficer(app, embed)
	}

	return nil
}

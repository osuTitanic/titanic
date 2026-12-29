package bot

import (
	"log/slog"

	"github.com/osuTitanic/titanic/internal/state"
	"github.com/osuTitanic/titanic/services/anchor/internal/clients/bancho"
)

type BanchoBot struct {
	bancho.ClientBase
}

func NewBanchoBot(userId int, app *state.State) (*BanchoBot, error) {
	botUser, err := app.Users.ById(
		1,
		"Stats",
		"Groups",
		"Groups.Group",
		"Relationships",
		"TargetRelationships",
	)
	if err != nil {
		return nil, err
	}

	bot := &BanchoBot{
		Identifier: "127.0.0.1",
		Logger:     slog.Default().With("component", "BanchoBot"),
	}
	bot.SetUser(
		botUser,
		botUser.PreferredMode,
	)

	if err := bot.ReloadRankings(app.Rankings); err != nil {
		bot.Logger.Warn("Failed to load rankings", "error", err)
	}
	if err := bot.UpdateGeolocation(false, app.Location); err != nil {
		bot.Logger.Warn("Failed to resolve geolocation", "error", err)
	}
	return bot, nil
}

func (bot *BanchoBot) IsIrc() bool {
	return true
}

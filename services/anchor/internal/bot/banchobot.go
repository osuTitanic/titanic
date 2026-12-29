package bot

import (
	"log/slog"

	"github.com/osuTitanic/titanic/internal/state"
	"github.com/osuTitanic/titanic/services/anchor/internal/chat"
	"github.com/osuTitanic/titanic/services/anchor/internal/clients/bancho"
	"github.com/osuTitanic/titanic/services/anchor/internal/models"
	"github.com/osuTitanic/titanic/services/anchor/internal/players"
)

type BanchoBot struct {
	bancho.ClientBase

	// Application context
	app     *state.State
	chat    *chat.ChatService
	players *players.PlayerService
}

func NewBanchoBot(userId int, app *state.State, chat *chat.ChatService, players *players.PlayerService) (*BanchoBot, error) {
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
		app:        app,
		chat:       chat,
		players:    players,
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

func (bot *BanchoBot) ToChannel(message string, target string) {
	channel := bot.chat.GetChannel(target)
	if channel == nil {
		return
	}
	channel.SendMessage(bot, message, bot.app)
}

func (bot *BanchoBot) ToUser(message string, target string) {
	bot.chat.HandlePrivateMessage(bot, message, target)
}

func (bot *BanchoBot) HandleCommand(sender models.UserInfo, message string) {
	// TODO: Parse command & log individual command parts here
	bot.Logger.Info("Command received", "sender", sender.Name(), "message", message)
}

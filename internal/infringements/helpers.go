package infringements

import (
	"fmt"
	"strings"
	"time"

	"github.com/osuTitanic/titanic/internal/discord"
	"github.com/osuTitanic/titanic/internal/schemas"
	"github.com/osuTitanic/titanic/internal/state"
)

var RejectedPermissionsForSilenced = []string{
	"chat.messages.private.create",
	"chat.messages.create",
	"users.profile.update",
	"beatmaps.comments.submit",
	"bancho.screenshots.upload",
	"bancho.matches.create",
	"bancho.matches.join",
	"forum.topics.create",
	"forum.topics.edit",
	"forum.posts.create",
	"forum.posts.edit",
	"benchmarks.submit",
}

func notifyOfficer(app *state.State, embeds ...discord.Embed) {
	if err := app.Officer.Call(discord.OfficerTagModeration, "", embeds...); err != nil {
		app.Logger.Warn("Failed to send moderation officer notification", "error", err)
	}
}

func newEmbed(title, description string, color int) discord.Embed {
	return discord.Embed{
		Title:       new(title),
		Description: new(description),
		Color:       new(color),
		Timestamp:   new(time.Now()),
	}
}

func formatUserLink(app *state.State, user *schemas.User) string {
	baseUrl := strings.TrimRight(app.Config.OsuBaseUrl(), "/")
	return fmt.Sprintf("[%s](%s/u/%d)", user.Name, baseUrl, user.Id)
}

func optionalReason(reason string) *string {
	trimmed := strings.TrimSpace(reason)
	if trimmed == "" {
		return nil
	}
	return &trimmed
}

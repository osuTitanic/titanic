package chat

import "github.com/osuTitanic/titanic/internal/schemas"

var defaultChannels []*schemas.Channel = []*schemas.Channel{
	{
		Name:             "#osu",
		Topic:            "The official osu! channel",
		ReadPermissions:  1,
		WritePermissions: 1,
	},
	{
		Name:             "#announce",
		Topic:            "Automated announcements of stuff going on in osu!",
		ReadPermissions:  1,
		WritePermissions: 16,
	},
	{
		Name:             "#lobby",
		Topic:            "Multiplayer lobby discussion room",
		ReadPermissions:  1,
		WritePermissions: 1,
	},
}

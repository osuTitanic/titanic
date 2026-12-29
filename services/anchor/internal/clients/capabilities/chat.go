package capabilities

import "github.com/osuTitanic/titanic/services/anchor/internal/models"

type Chat interface {
	AllowMessage() bool
	DeliverMessage(models.Message) error
	DeliverAwayNotice(models.Message) error
	DeliverTargetSilenced(string) error
	DeliverTargetBlocked(string) error
	DeliverTargetFriendOnlyDMs(string) error
}

type Channels interface {
	DeliverChannelList(...models.Channel) error
	DeliverChannelUpdate(models.Channel) error
	DeliverChannelJoined(models.Channel) error
	DeliverChannelRevoked(string) error
}

type ChannelMembers interface {
	DeliverChannelMembers(models.Channel, ...models.UserInfo) error
	DeliverChannelMemberJoined(models.Channel, models.UserInfo) error
	DeliverChannelMemberLeft(models.Channel, models.UserInfo) error
}

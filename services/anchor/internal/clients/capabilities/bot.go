package capabilities

import "github.com/osuTitanic/titanic/services/anchor/internal/models"

type Bot interface {
	HandleCommand(sender models.UserInfo, message string)

	ToChannel(message string, target string)
	ToUser(message string, target string)
}

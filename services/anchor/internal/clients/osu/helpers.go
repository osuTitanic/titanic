package osu

import (
	"github.com/Lekuruu/chio-go"
	"github.com/osuTitanic/titanic/services/anchor/internal/models"
)

// we can't pass in []models.UserInfo as []chio.UserInfo because go sometimes actually sucks
// soooooooooo here comes the perfect solution

type userInfoList struct {
	users []models.UserInfo
}

func (list *userInfoList) UserCount() int {
	return len(list.users)
}

func (list *userInfoList) User(index int) chio.UserInfo {
	return list.users[index]
}

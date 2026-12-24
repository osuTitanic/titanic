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

type localChannel struct {
	name string
}

func newLocalChannel(name string) *localChannel {
	return &localChannel{name: name}
}

func (channel *localChannel) Name() string {
	return channel.name
}

func (channel *localChannel) Topic() string {
	return "Client-side channel"
}

func (channel *localChannel) Owner() string {
	return "BanchoBot"
}

func (channel *localChannel) UserCount() int {
	return 1
}

func (channel *localChannel) Autojoin() bool {
	return false
}

func (channel *localChannel) Public() bool {
	return false
}

func (channel *localChannel) CanRead(_ models.UserPresence) bool {
	return true
}

func (channel *localChannel) CanWrite(_ models.UserPresence) bool {
	return true
}

// another one

type replayFrameBundleAdapter struct {
	models.ReplayFrameBundle
}

func (b replayFrameBundleAdapter) Frame(index int) chio.ReplayFrame {
	return b.ReplayFrameBundle.Frame(index)
}

func (b replayFrameBundleAdapter) ScoreFrame() (chio.ScoreFrame, bool) {
	return b.ReplayFrameBundle.ScoreFrame()
}

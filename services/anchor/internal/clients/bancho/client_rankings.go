package bancho

import (
	"github.com/osuTitanic/titanic/internal/constants"
	"github.com/osuTitanic/titanic/services/anchor/internal/models"
)

// Users are able to switch between different ranking systems
// e.g. ppv2, ppv1, score, ...

func (client *ClientBase) SetRanking(ranking constants.RankingType) {
	client.ranking = ranking
}

func (client *ClientBase) WithRanking(user models.UserInfo) models.UserInfo {
	rank := user.RankFor(client.ranking)
	if rank == 0 {
		return user
	}
	if rank == user.Rank() {
		return user
	}
	return &clientWithRank{user, rank}
}

type clientWithRank struct {
	models.UserInfo
	rank int32
}

func (view *clientWithRank) Rank() int32 {
	return view.rank
}

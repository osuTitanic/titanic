package bancho

import (
	"cmp"

	"github.com/osuTitanic/titanic/internal/constants"
	"github.com/osuTitanic/titanic/services/anchor/internal/models"
)

// Users are able to switch between different ranking systems
// e.g. ppv2, ppv1, score, ...

func (client *ClientBase) SetRanking(ranking constants.RankingType) {
	client.ranking = ranking
}

func (client *ClientBase) WithRanking(user models.UserInfo) models.UserInfo {
	return &clientWithRanking{user, client.ranking}
}

// Helper struct to make client appear to have a different rank
// based on what ranking type was provided in the struct

type clientWithRanking struct {
	models.UserInfo
	Ranking constants.RankingType
}

func (view *clientWithRanking) Rank() int32 {
	return cmp.Or(
		// Show the rank for the selected ranking
		view.RankFor(view.Ranking),
		// or fallback to the regular global rank
		view.UserInfo.Rank(),
	)
}

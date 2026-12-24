package bancho

import (
	"github.com/osuTitanic/titanic/internal/constants"
)

// Users are able to switch between different ranking systems
// e.g. ppv2, ppv1, score, ...

func (client *ClientBase) SetRanking(ranking constants.RankingType) {
	client.ranking = ranking
}

func (client *ClientBase) SelectedRanking() constants.RankingType {
	return client.ranking
}

func (client *ClientBase) WithRanking(ranking constants.RankingType) Client {
	return &clientWithRanking{client, ranking}
}

func (client *ClientBase) RankFor(ranking constants.RankingType) int32 {
	if rank, ok := client.rankings[ranking]; ok {
		return int32(rank)
	}
	return 0
}

// Helper struct to make client appear to have a different rank
// based on what ranking type was provided in the struct

type clientWithRanking struct {
	Client
	Ranking constants.RankingType
}

func (view *clientWithRanking) Rank() int32 {
	return view.RankFor(view.Ranking)
}

package repositories

import (
	"errors"
	"fmt"
	"time"

	"github.com/osuTitanic/titanic/internal/constants"
	"github.com/osuTitanic/titanic/internal/schemas"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type ScoreRepository struct {
	db *gorm.DB
}

type FailtimeDistribution struct {
	Fails [100]int64
	Exits [100]int64
}

type BeatmapLeaderboardFilter struct {
	BeatmapId int
	Mode      constants.Mode
	Mods      *constants.Mods
	Country   *string
	FriendsOf *int
}

func NewScoreRepository(db *gorm.DB) *ScoreRepository {
	return &ScoreRepository{db: db}
}

func (r *ScoreRepository) Create(score *schemas.Score) error {
	return r.db.Omit(clause.Associations).Create(score).Error
}

func (r *ScoreRepository) Delete(score *schemas.Score) error {
	return r.db.Delete(score).Error
}

func (r *ScoreRepository) Update(updates *schemas.Score, columns ...string) (int64, error) {
	return CommonUpdate(r.db, updates, columns...)
}

func (r *ScoreRepository) UpdateReplayViews(scoreId int64) error {
	return r.db.Model(&schemas.Score{}).
		Where("id = ?", scoreId).
		UpdateColumn("replay_views", gorm.Expr("replay_views + ?", 1)).
		Error
}

func (r *ScoreRepository) UpdateByBeatmapId(updates *schemas.Score, columns ...string) (int64, error) {
	if len(columns) == 0 {
		return 0, errors.New("at least one column must be specified")
	}
	result := r.db.Model(&schemas.Score{}).Where("beatmap_id = ?", updates.BeatmapId).Select(columns).Updates(updates)
	return result.RowsAffected, result.Error
}

func (r *ScoreRepository) SetHiddenByUserId(userId int, hidden bool) (int64, error) {
	result := r.db.Model(&schemas.Score{}).
		Where("user_id = ?", userId).
		Update("hidden", hidden)
	return result.RowsAffected, result.Error
}

func (r *ScoreRepository) ById(id int64, preload ...string) (*schemas.Score, error) {
	var score schemas.Score
	err := Preloaded(r.db, preload).Where("id = ?", id).First(&score).Error
	return LookupResult(&score, err)
}

func (r *ScoreRepository) ByReplayChecksum(checksum string) (*schemas.Score, error) {
	var score schemas.Score
	err := r.db.Where("replay_md5 = ?", checksum).First(&score).Error
	return LookupResult(&score, err)
}

func (r *ScoreRepository) ManyById(ids []int64, preload ...string) ([]*schemas.Score, error) {
	if len(ids) == 0 {
		return []*schemas.Score{}, nil
	}

	var scores []*schemas.Score
	err := Preloaded(r.db, preload).Where("id IN ?", ids).Find(&scores).Error
	return scores, err
}

func (r *ScoreRepository) Many(critera map[string]any, order string, offset, limit int, preload ...string) ([]*schemas.Score, error) {
	var scores []*schemas.Score
	query := Preloaded(r.db, preload)

	for key, value := range critera {
		query = query.Where(key, value)
	}
	if order != "" {
		query = query.Order(order)
	}

	if offset >= 0 {
		query = query.Offset(offset)
	}
	if limit >= 0 {
		query = query.Limit(limit)
	}
	err := query.Find(&scores).Error
	return scores, err
}

func (r *ScoreRepository) Count(critera map[string]any) (int64, error) {
	var count int64
	query := r.db.Model(&schemas.Score{})

	for key, value := range critera {
		query = query.Where(key, value)
	}
	err := query.Count(&count).Error
	return count, err
}

func (r *ScoreRepository) CountTotal() (int64, error) {
	var count int64
	err := r.db.Model(&schemas.Score{}).Count(&count).Error
	return count, err
}

func (r *ScoreRepository) FetchWithZeroPP(preload ...string) ([]*schemas.Score, error) {
	var scores []*schemas.Score
	err := Preloaded(r.db, preload).
		Where("pp = ?", 0).
		Where("hidden = ?", false).
		Where("status >= ?", constants.ScoreStatusSubmitted).
		Find(&scores).Error
	return scores, err
}

func (r *ScoreRepository) FetchBest(userId int, mode constants.Mode, preload ...string) ([]*schemas.Score, error) {
	// A negative limit cancels the limit clause entirely -> it will fetch every pb
	return r.FetchBestRange(userId, mode, -1, 0, preload...)
}

func (r *ScoreRepository) FetchBestRange(userId int, mode constants.Mode, limit, offset int, preload ...string) ([]*schemas.Score, error) {
	var scores []*schemas.Score
	err := bestScoresQuery(userId, mode, "status", ppBeatmapStatuses(), Preloaded(r.db, preload)).
		Order("scores.pp DESC").
		Offset(offset).
		Limit(limit).
		Find(&scores).Error
	return scores, err
}

func (r *ScoreRepository) FetchBestPPv1(userId int, mode constants.Mode, preload ...string) ([]*schemas.Score, error) {
	// A negative limit cancels the limit clause entirely -> it will fetch every pb
	return r.FetchBestPPv1Range(userId, mode, -1, 0, preload...)
}

func (r *ScoreRepository) FetchBestPPv1Range(userId int, mode constants.Mode, limit, offset int, preload ...string) ([]*schemas.Score, error) {
	var scores []*schemas.Score
	err := bestScoresQuery(userId, mode, "status_score", ppBeatmapStatuses(), Preloaded(r.db, preload)).
		Order("scores.ppv1 DESC, scores.submitted_at ASC, scores.id ASC").
		Offset(offset).
		Limit(limit).
		Find(&scores).Error
	return scores, err
}

func (r *ScoreRepository) FetchBestCount(userId int, mode constants.Mode) (int, error) {
	var count int64
	err := bestScoresQuery(userId, mode, "status", ppBeatmapStatuses(), r.db.Model(&schemas.Score{})).
		Count(&count).Error
	return int(count), err
}

func (r *ScoreRepository) FetchBestPPv1Count(userId int, mode constants.Mode) (int, error) {
	var count int64
	err := bestScoresQuery(userId, mode, "status_score", ppBeatmapStatuses(), r.db.Model(&schemas.Score{})).
		Count(&count).Error
	return int(count), err
}

func (r *ScoreRepository) FetchPPRecord(mode constants.Mode, preload ...string) (*schemas.Score, error) {
	var score schemas.Score
	err := Preloaded(r.db, preload).
		Joins("JOIN beatmaps ON beatmaps.id = scores.beatmap_id").
		Where("beatmaps.status IN ?", ppBeatmapStatuses()).
		Where("scores.mode = ?", mode).
		Where("scores.status >= ?", constants.ScoreStatusBest).
		Where("scores.hidden = ?", false).
		Order("scores.pp DESC, scores.submitted_at ASC, scores.id ASC").
		First(&score).
		Error
	return LookupResult(&score, err)
}

func (r *ScoreRepository) FetchBestByScore(userId int, mode constants.Mode, preload ...string) ([]*schemas.Score, error) {
	var scores []*schemas.Score
	err := bestScoresQuery(userId, mode, "status_score", scoreBeatmapStatuses(), Preloaded(r.db, preload)).
		Order("total_score DESC, submitted_at ASC, id ASC").
		Find(&scores).Error
	return scores, err
}

func (r *ScoreRepository) FetchPassed(userId int, mode constants.Mode, preload ...string) ([]*schemas.Score, error) {
	var scores []*schemas.Score
	err := Preloaded(r.db, preload).
		Where("user_id = ?", userId).
		Where("mode = ?", mode).
		Where("status > 1").
		Where("hidden = ?", false).
		Find(&scores).Error
	return scores, err
}

func (r *ScoreRepository) FetchRangeScores(beatmapId int, mode constants.Mode, limit, offset int, preload ...string) ([]*schemas.Score, error) {
	var scores []*schemas.Score
	err := Preloaded(r.db, preload).
		Where("beatmap_id = ?", beatmapId).
		Where("mode = ?", mode).
		Where("status_score = ?", constants.ScoreStatusBest).
		Where("hidden = ?", false).
		Order("total_score DESC, submitted_at ASC, id ASC").
		Offset(offset).
		Limit(limit).
		Find(&scores).Error
	return scores, err
}

func (r *ScoreRepository) FetchRangeScoresMods(beatmapId int, mode constants.Mode, mods constants.Mods, limit, offset int, preload ...string) ([]*schemas.Score, error) {
	var scores []*schemas.Score
	err := Preloaded(r.db, preload).
		Where("beatmap_id = ?", beatmapId).
		Where("mode = ?", mode).
		Where("status_score IN ?", []constants.ScoreStatus{constants.ScoreStatusBest, constants.ScoreStatusMods}).
		Where("hidden = ?", false).
		Where("mods = ?", mods).
		Order("total_score DESC, submitted_at ASC, id ASC").
		Offset(offset).
		Limit(limit).
		Find(&scores).Error
	return scores, err
}

func (r *ScoreRepository) FetchLeaderboardScores(filter BeatmapLeaderboardFilter, limit int, preload ...string) ([]*schemas.Score, error) {
	query, err := leaderboardQuery(filter, Preloaded(r.db, preload))
	if err != nil {
		return nil, err
	}

	var scores []*schemas.Score
	err = query.
		Order("scores.total_score DESC, scores.submitted_at ASC, scores.id ASC").
		Limit(limit).
		Find(&scores).
		Error
	return scores, err
}

func (r *ScoreRepository) FetchLeaderboardCount(filter BeatmapLeaderboardFilter) (int, error) {
	query, err := leaderboardQuery(filter, r.db)
	if err != nil {
		return 0, err
	}

	var count int64
	err = query.Count(&count).Error
	return int(count), err
}

func (r *ScoreRepository) FetchLeaderboardPersonalBest(filter BeatmapLeaderboardFilter, userId int, preload ...string) (*schemas.Score, error) {
	query, err := leaderboardQuery(filter, Preloaded(r.db, preload))
	if err != nil {
		return nil, err
	}

	var score schemas.Score
	err = query.
		Where("scores.user_id = ?", userId).
		Order("scores.total_score DESC, scores.submitted_at ASC, scores.id ASC").
		First(&score).
		Error
	return LookupResult(&score, err)
}

func (r *ScoreRepository) FetchLeaderboardScoreIndex(filter BeatmapLeaderboardFilter, score *schemas.Score) (int, error) {
	if score == nil {
		return 0, nil
	}

	query, err := leaderboardQuery(filter, r.db)
	if err != nil {
		return 0, err
	}

	rankedScoresSelect := fmt.Sprintf(
		"scores.id, ROW_NUMBER() OVER (%s) AS leaderboard_rank",
		"ORDER BY scores.total_score DESC, scores.submitted_at ASC, scores.id ASC",
	)
	rankedScores := query.Select(rankedScoresSelect)

	var rank int
	err = r.db.
		Table("(?) AS ranked_scores", rankedScores).
		Select("ranked_scores.leaderboard_rank").
		Where("ranked_scores.id = ?", score.Id).
		Scan(&rank).
		Error
	return rank, err
}

func (r *ScoreRepository) FetchPersonalBest(beatmapId, userId int, mode constants.Mode, preload ...string) (*schemas.Score, error) {
	var score schemas.Score
	err := Preloaded(r.db, preload).
		Where("beatmap_id = ?", beatmapId).
		Where("user_id = ?", userId).
		Where("mode = ?", mode).
		Where("status_score = ?", constants.ScoreStatusBest).
		Where("hidden = ?", false).
		First(&score).Error
	return LookupResult(&score, err)
}

func (r *ScoreRepository) FetchPersonalBests(beatmapId, userId int, mode constants.Mode) (performanceBest, scoreBest *schemas.Score, err error) {
	var candidates []*schemas.Score
	err = r.db.
		Where("beatmap_id = ?", beatmapId).
		Where("user_id = ?", userId).
		Where("mode = ?", mode).
		Where("status = ? OR status_score = ?", constants.ScoreStatusBest, constants.ScoreStatusBest).
		Where("hidden = ?", false).
		Find(&candidates).Error
	if err != nil {
		return nil, nil, err
	}

	for _, candidate := range candidates {
		if candidate.StatusPP == constants.ScoreStatusBest {
			performanceBest = candidate
		}
		if candidate.StatusScore == constants.ScoreStatusBest {
			scoreBest = candidate
		}
	}
	return performanceBest, scoreBest, nil
}

func (r *ScoreRepository) FetchModsPerformanceBest(beatmapId, userId int, mode constants.Mode, mods constants.Mods) (*schemas.Score, error) {
	var score schemas.Score
	err := r.db.
		Where("beatmap_id = ?", beatmapId).
		Where("user_id = ?", userId).
		Where("mode = ?", mode).
		Where("status IN ?", []constants.ScoreStatus{constants.ScoreStatusBest, constants.ScoreStatusMods}).
		Where("hidden = ?", false).
		Where("mods = ?", mods).
		First(&score).Error
	return LookupResult(&score, err)
}

func (r *ScoreRepository) FetchModsScoreBest(beatmapId, userId int, mode constants.Mode, mods constants.Mods) (*schemas.Score, error) {
	var score schemas.Score
	err := r.db.
		Where("beatmap_id = ?", beatmapId).
		Where("user_id = ?", userId).
		Where("mode = ?", mode).
		Where("status_score IN ?", []constants.ScoreStatus{constants.ScoreStatusBest, constants.ScoreStatusMods}).
		Where("hidden = ?", false).
		Where("mods = ?", mods).
		First(&score).Error
	return LookupResult(&score, err)
}

func (r *ScoreRepository) FetchGradeCounts(userId int, mode constants.Mode) (map[constants.Grade]int, error) {
	counts := make(map[constants.Grade]int)
	var results []struct {
		Grade constants.Grade
		Count int
	}
	err := r.db.Model(&schemas.Score{}).
		Select("grade, COUNT(id) AS count").
		Where("user_id = ?", userId).
		Where("mode = ?", mode).
		Where("status_score = ?", constants.ScoreStatusBest).
		Where("hidden = ?", false).
		Where("grade NOT IN ?", []constants.Grade{constants.GradeF, constants.GradeN}).
		Group("grade").
		Scan(&results).Error
	if err != nil {
		return nil, err
	}
	for _, result := range results {
		counts[result.Grade] = result.Count
	}
	return counts, nil
}

func (r *ScoreRepository) FetchScoreAbove(beatmapId int, mode constants.Mode, totalScore int64, preload ...string) (*schemas.Score, error) {
	var score schemas.Score
	err := Preloaded(r.db, preload).
		Where("beatmap_id = ?", beatmapId).
		Where("mode = ?", mode).
		Where("total_score > ?", totalScore).
		Where("status_score = ?", constants.ScoreStatusBest).
		Where("hidden = ?", false).
		Order("total_score ASC, submitted_at ASC, id ASC").
		First(&score).Error
	return LookupResult(&score, err)
}

func (r *ScoreRepository) FetchScoreIndex(score *schemas.Score) (scoreRank int, err error) {
	if score.Id > 0 && score.StatusScore == constants.ScoreStatusBest && !score.Hidden {
		// Score exists & is a pb -> fetch its rank on the leaderboard by ID
		scoreRank, err = r.FetchScoreIndexById(
			score.Id, score.BeatmapId, score.Mode,
		)
	} else {
		// Score is not a pb / does not exist yet -> fetch the potential rank
		scoreRank, err = r.FetchScoreIndexByTscore(
			score.TotalScore, score.SubmittedAt,
			score.BeatmapId, score.Mode,
		)
	}
	return scoreRank, err
}

// FetchScoreIndexById fetches the rank of a score on the leaderboard, which is expected to be a pb score.
// It will return 0 if the score is not found on the leaderboard.
func (r *ScoreRepository) FetchScoreIndexById(scoreId int64, beatmapId int, mode constants.Mode) (int, error) {
	rankQuery := `
		SELECT rank
		FROM (
			SELECT
				id,
				ROW_NUMBER() OVER (
					ORDER BY total_score DESC, submitted_at ASC, id ASC
				) AS rank
			FROM scores
			WHERE beatmap_id = ?
				AND mode = ?
				AND hidden = FALSE
				AND status_score = ?
		) AS ranked
		WHERE id = ?
	`
	var rank int
	err := r.db.Raw(
		rankQuery,
		beatmapId,
		mode,
		constants.ScoreStatusBest,
		scoreId,
	).Scan(&rank).Error
	if err != nil {
		return 0, err
	}
	return rank, nil
}

// FetchScoreIndexByTscore fetches the theoretical rank of a score on the leaderboard based on its total score & submission time.
// It should be used for scores that are not yet on the leaderboard / not a pb.
func (r *ScoreRepository) FetchScoreIndexByTscore(totalScore int64, submittedAt time.Time, beatmapId int, mode constants.Mode) (int, error) {
	var precedingScores int64
	err := r.db.Model(&schemas.Score{}).
		Where("beatmap_id = ?", beatmapId).
		Where("mode = ?", mode).
		Where("hidden = ?", false).
		Where("status_score = ?", constants.ScoreStatusBest).
		Where(
			"total_score > ? OR (total_score = ? AND submitted_at <= ?)",
			totalScore,
			totalScore,
			submittedAt,
		).
		Count(&precedingScores).Error
	if err != nil {
		return 0, err
	}
	return int(precedingScores) + 1, nil
}

func (r *ScoreRepository) FetchLeaderScores(userId int, mode constants.Mode, limit, offset int, preload ...string) ([]*schemas.Score, error) {
	leaderSubquery := `
		scores.id = (
			SELECT leader.id
			FROM scores AS leader
			WHERE leader.beatmap_id = scores.beatmap_id
				AND leader.mode = scores.mode
				AND leader.status_score = ?
				AND leader.hidden = FALSE
			ORDER BY leader.total_score DESC, leader.submitted_at ASC, leader.id ASC
			LIMIT 1
		)
	`

	var scores []*schemas.Score
	err := Preloaded(r.db, preload).
		Joins("JOIN beatmaps ON beatmaps.id = scores.beatmap_id").
		Where("beatmaps.status > 0").
		Where("scores.user_id = ?", userId).
		Where("scores.mode = ?", mode).
		Where("scores.status_score = ?", constants.ScoreStatusBest).
		Where("scores.hidden = ?", false).
		Where(leaderSubquery, constants.ScoreStatusBest).
		Order("scores.id DESC").
		Offset(offset).
		Limit(limit).
		Find(&scores).Error
	return scores, err
}

func (r *ScoreRepository) FetchLeaderCount(userId int, mode constants.Mode) (int, error) {
	query := `
		SELECT COUNT(DISTINCT s.beatmap_id)
		FROM scores s
		JOIN beatmaps ON beatmaps.id = s.beatmap_id
		WHERE beatmaps.status > ?
			AND s.user_id = ?
			AND s.mode = ?
			AND s.hidden = FALSE
			AND s.status_score = ?
			AND s.id = (
				SELECT leader.id
				FROM scores AS leader
				WHERE leader.beatmap_id = s.beatmap_id
					AND leader.mode = s.mode
					AND leader.hidden = FALSE
					AND leader.status_score = ?
				ORDER BY leader.total_score DESC, leader.submitted_at ASC, leader.id ASC
				LIMIT 1
			)
	`

	var count int
	err := r.db.Raw(
		query,
		constants.BeatmapStatusPending,
		userId,
		mode,
		constants.ScoreStatusBest,
		constants.ScoreStatusBest,
	).Scan(&count).Error
	return count, err
}

func (r *ScoreRepository) FetchRecentByUser(userId int, mode constants.Mode, limit int, minStatus constants.ScoreStatus, preload ...string) ([]*schemas.Score, error) {
	var scores []*schemas.Score
	err := Preloaded(r.db, preload).
		Where("user_id = ?", userId).
		Where("mode = ?", mode).
		Where("status >= ?", minStatus).
		Where("hidden = ?", false).
		Order("id DESC").
		Limit(limit).
		Find(&scores).Error
	return scores, err
}

func (r *ScoreRepository) FetchMostWatchedByUser(userId int, mode constants.Mode, limit int, preload ...string) ([]*schemas.Score, error) {
	var scores []*schemas.Score
	err := Preloaded(r.db, preload).
		Where("user_id = ?", userId).
		Where("mode = ?", mode).
		Where("replay_views > 0").
		Where("hidden = ?", false).
		Where("failtime IS NULL").
		Order("replay_views DESC").
		Order("id DESC").
		Limit(limit).
		Find(&scores).Error
	return scores, err
}

func (r *ScoreRepository) FetchPinned(userId int, mode constants.Mode, limit, offset int, preload ...string) ([]*schemas.Score, error) {
	var scores []*schemas.Score
	err := pinnedQuery(userId, mode, Preloaded(r.db, preload)).
		Order("pp DESC").
		Offset(offset).
		Limit(limit).
		Find(&scores).Error
	return scores, err
}

func (r *ScoreRepository) FetchPinnedCount(userId int, mode constants.Mode) (int, error) {
	var count int64
	err := pinnedQuery(userId, mode, r.db.Model(&schemas.Score{})).
		Count(&count).Error
	return int(count), err
}

func (r *ScoreRepository) FetchSubmittedTimestamps(userId int, mode constants.Mode) ([]time.Time, error) {
	timestamps := make([]time.Time, 0)
	err := r.db.Model(&schemas.Score{}).
		Where("hidden = ?", false).
		Where("user_id = ?", userId).
		Where("mode = ?", mode).
		Pluck("submitted_at", &timestamps).Error
	return timestamps, err
}

func (r *ScoreRepository) FetchCompletedBeatmapsetIds(userId int) ([]int, error) {
	var beatmapsetIds []int
	err := r.db.Model(&schemas.Score{}).
		Distinct("beatmaps.set_id").
		Joins("JOIN beatmaps ON beatmaps.id = scores.beatmap_id").
		Where("scores.user_id = ?", userId).
		Where("scores.status = ?", constants.ScoreStatusBest).
		Where("scores.hidden = ?", false).
		Pluck("beatmaps.set_id", &beatmapsetIds).
		Error
	return beatmapsetIds, err
}

func (r *ScoreRepository) FetchFailtimeDistribution(beatmapId int, mode constants.Mode, totalLength int) (FailtimeDistribution, error) {
	var distribution FailtimeDistribution
	if totalLength <= 0 {
		return distribution, errors.New("beatmap total length must be positive")
	}

	var results []struct {
		Status  constants.ScoreStatus
		Percent int
		Count   int64
	}
	err := r.db.Model(&schemas.Score{}).
		Select(`
			status_score AS status,
			GREATEST(
				1,
				LEAST(100, ROUND(failtime::numeric * 100 / (? * 1000))::int)
			) AS percent,
			COUNT(*) AS count
		`, totalLength).
		Where("beatmap_id = ?", beatmapId).
		Where("mode = ?", mode).
		Where("failtime > 0").
		Where("status_score IN ?", []constants.ScoreStatus{constants.ScoreStatusFailed, constants.ScoreStatusExited}).
		Group("status_score, percent").
		Scan(&results).Error
	if err != nil {
		return distribution, err
	}

	for _, result := range results {
		index := result.Percent - 1
		switch result.Status {
		case constants.ScoreStatusFailed:
			distribution.Fails[index] = result.Count
		case constants.ScoreStatusExited:
			distribution.Exits[index] = result.Count
		}
	}
	return distribution, nil
}

func (r *ScoreRepository) FetchAchievementMapActivity(userId, beatmapId int, mode constants.Mode, since time.Time) (playCount int, hadD bool, err error) {
	var result struct {
		PlayCount int
		DCount    int
	}
	err = r.db.Model(&schemas.Score{}).
		Select(
			"COUNT(*) AS play_count, COALESCE(SUM(CASE WHEN grade = ? THEN 1 ELSE 0 END), 0) AS d_count",
			constants.GradeD,
		).
		Where("user_id = ?", userId).
		Where("beatmap_id = ?", beatmapId).
		Where("mode = ?", mode).
		Where("submitted_at > ?", since).
		Scan(&result).
		Error
	return result.PlayCount, result.DCount > 0, err
}

func pinnedQuery(userId int, mode constants.Mode, query *gorm.DB) *gorm.DB {
	return query.
		Where("user_id = ?", userId).
		Where("mode = ?", mode).
		Where("status > ?", 1).
		Where("hidden = ?", false).
		Where("pinned = ?", true)
}

func bestScoresQuery(userId int, mode constants.Mode, statusColumn string, statuses []constants.BeatmapStatus, query *gorm.DB) *gorm.DB {
	return query.
		Joins("JOIN beatmaps ON beatmaps.id = scores.beatmap_id").
		Where("beatmaps.status IN ?", statuses).
		Where("scores.user_id = ?", userId).
		Where("scores.mode = ?", mode).
		Where("scores."+statusColumn+" = ?", constants.ScoreStatusBest).
		Where("scores.hidden = ?", false)
}

func ppBeatmapStatuses() []constants.BeatmapStatus {
	return []constants.BeatmapStatus{
		constants.BeatmapStatusRanked,
		constants.BeatmapStatusApproved,
	}
}

func scoreBeatmapStatuses() []constants.BeatmapStatus {
	return []constants.BeatmapStatus{
		constants.BeatmapStatusRanked,
		constants.BeatmapStatusApproved,
		constants.BeatmapStatusQualified,
		constants.BeatmapStatusLoved,
	}
}

func leaderboardQuery(filter BeatmapLeaderboardFilter, db *gorm.DB) (*gorm.DB, error) {
	query := db.Model(&schemas.Score{}).
		Where("scores.beatmap_id = ?", filter.BeatmapId).
		Where("scores.mode = ?", filter.Mode).
		Where("scores.hidden = ?", false)

	if filter.Mods == nil {
		query = query.
			Where("scores.status_score = ?", constants.ScoreStatusBest)
	} else {
		query = query.
			Where("scores.status_score IN ?", []constants.ScoreStatus{constants.ScoreStatusBest, constants.ScoreStatusMods}).
			Where("scores.mods = ?", *filter.Mods)
	}

	if filter.Country != nil {
		query = query.
			Joins("JOIN users AS leaderboard_users ON leaderboard_users.id = scores.user_id").
			Where("leaderboard_users.country = ?", *filter.Country)
	}
	if filter.FriendsOf != nil {
		query = query.Where(
			// Select either the user or the user's friends
			`(
				scores.user_id = ?
				OR EXISTS (
					SELECT 1
					FROM relationships AS leaderboard_relationships
					WHERE leaderboard_relationships.user_id = ?
						AND leaderboard_relationships.target_id = scores.user_id
						AND leaderboard_relationships.status = ?
				)
			)`,
			*filter.FriendsOf,
			*filter.FriendsOf,
			constants.RelationshipStatusFriend,
		)
	}

	return query, nil
}

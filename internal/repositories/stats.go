package repositories

import (
	"github.com/osuTitanic/titanic/internal/constants"
	"github.com/osuTitanic/titanic/internal/schemas"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type StatsRepository struct {
	db *gorm.DB
}

func NewStatsRepository(db *gorm.DB) *StatsRepository {
	return &StatsRepository{db: db}
}

func (r *StatsRepository) Create(stats *schemas.Stats) error {
	return r.db.Create(stats).Error
}

func (r *StatsRepository) Delete(stats *schemas.Stats) error {
	return r.db.Delete(stats).Error
}

func (r *StatsRepository) DeleteByUserId(userId int) (int64, error) {
	result := r.db.Where("id = ?", userId).Delete(&schemas.Stats{})
	return result.RowsAffected, result.Error
}

func (r *StatsRepository) Update(updates *schemas.Stats, columns ...string) (int64, error) {
	return CommonUpdate(
		r.db.Where("id = ? AND mode = ?", updates.UserId, updates.Mode),
		updates,
		columns...,
	)
}

func (r *StatsRepository) UpdateReplayViews(userId int, mode constants.Mode) error {
	return r.db.Model(&schemas.Stats{}).
		Where("id = ? AND mode = ?", userId, mode).
		UpdateColumn("replay_views", gorm.Expr("replay_views + ?", 1)).
		Error
}

func (r *StatsRepository) ResetRanksByUserId(userId int) (int64, error) {
	result := r.db.Model(&schemas.Stats{}).
		Where("id = ?", userId).
		Update("rank", 0)
	return result.RowsAffected, result.Error
}

func (r *StatsRepository) ByMode(userId int, mode int, preload ...string) (*schemas.Stats, error) {
	var stats schemas.Stats
	err := Preloaded(r.db, preload).Where("id = ? AND mode = ?", userId, mode).First(&stats).Error
	return LookupResult(&stats, err)
}

func (r *StatsRepository) ByModeWithLock(userId int, mode constants.Mode) (*schemas.Stats, error) {
	var stats schemas.Stats
	err := r.db.
		Clauses(clause.Locking{Strength: "UPDATE"}).
		Where("id = ? AND mode = ?", userId, mode).
		First(&stats).Error
	return LookupResult(&stats, err)
}

func (r *StatsRepository) ManyByUserId(userId int, preload ...string) ([]*schemas.Stats, error) {
	var stats []*schemas.Stats
	err := Preloaded(r.db, preload).Where("id = ?", userId).Find(&stats).Error
	return stats, err
}

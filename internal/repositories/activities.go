package repositories

import (
	"time"

	"github.com/osuTitanic/titanic/internal/schemas"
	"gorm.io/gorm"
)

type ActivityRepository struct {
	db *gorm.DB
}

func NewActivityRepository(db *gorm.DB) *ActivityRepository {
	return &ActivityRepository{db: db}
}

func (r *ActivityRepository) Create(activity *schemas.Activity) error {
	return r.db.Create(activity).Error
}

func (r *ActivityRepository) CreateMany(activities []*schemas.Activity) error {
	if len(activities) == 0 {
		return nil
	}
	return r.db.Create(activities).Error
}

func (r *ActivityRepository) Delete(activity *schemas.Activity) error {
	return r.db.Delete(activity).Error
}

func (r *ActivityRepository) DeleteByUserId(userId int) (int64, error) {
	result := r.db.Where("user_id = ?", userId).Delete(&schemas.Activity{})
	return result.RowsAffected, result.Error
}

func (r *ActivityRepository) Update(updates *schemas.Activity, columns ...string) (int64, error) {
	return CommonUpdate(r.db, updates, columns...)
}

func (r *ActivityRepository) FetchRecentByUser(userId int, mode int, limit int, offset int, until time.Duration, preload ...string) ([]*schemas.Activity, error) {
	var activities []*schemas.Activity
	err := Preloaded(r.db, preload).
		Where("user_id = ?", userId).
		Where("mode = ?", mode).
		Where("time > ?", time.Now().Add(-until)).
		Where("hidden = ?", false).
		Order("id DESC").
		Offset(offset).
		Limit(limit).
		Find(&activities).Error
	return activities, err
}

func (r *ActivityRepository) FetchLatestByUser(userId int) (*schemas.Activity, error) {
	var activity schemas.Activity
	err := r.db.
		Where("user_id = ?", userId).
		Order("id DESC").
		First(&activity).
		Error
	return LookupResult(&activity, err)
}

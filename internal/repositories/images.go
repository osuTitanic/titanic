package repositories

import (
	"github.com/osuTitanic/titanic/internal/schemas"
	"gorm.io/gorm"
)

type ImageRepository struct {
	db *gorm.DB
}

func NewScreenshotRepository(db *gorm.DB) *ImageRepository {
	return &ImageRepository{db: db}
}

func (r *ImageRepository) Create(screenshot *schemas.Image) error {
	return r.db.Create(screenshot).Error
}

func (r *ImageRepository) Delete(screenshot *schemas.Image) error {
	return r.db.Delete(screenshot).Error
}

func (r *ImageRepository) DeleteByUserId(userId int) error {
	return r.db.Where("user_id = ?", userId).Delete(&schemas.Image{}).Error
}

func (r *ImageRepository) Update(updates *schemas.Image, columns ...string) (int64, error) {
	return CommonUpdate(r.db, updates, columns...)
}

func (r *ImageRepository) ById(id int, preload ...string) (*schemas.Image, error) {
	var screenshot schemas.Image
	err := Preloaded(r.db, preload).
		Where("id = ?", id).
		First(&screenshot).
		Error
	return LookupResult(&screenshot, err)
}

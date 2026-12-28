package repositories

import (
	"github.com/osuTitanic/titanic/internal/constants"
	"github.com/osuTitanic/titanic/internal/schemas"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type ClientRepository struct {
	db *gorm.DB
}

func NewClientRepository(db *gorm.DB) *ClientRepository {
	return &ClientRepository{db: db}
}

func (r *ClientRepository) Create(client *schemas.HardwareInfo) error {
	return r.db.Create(client).Error
}

func (r *ClientRepository) Ensure(client *schemas.HardwareInfo) error {
	return r.db.Clauses(clause.OnConflict{DoNothing: true}).Create(client).Error
}

func (r *ClientRepository) Delete(client *schemas.HardwareInfo) error {
	return r.db.Delete(client).Error
}

func (r *ClientRepository) Update(updates *schemas.HardwareInfo, columns ...string) (int64, error) {
	return CommonUpdate(
		r.db.Where(
			"user_id = ? AND executable = ? AND adapters = ? AND unique_id = ? AND disk_signature = ?",
			updates.UserId,
			updates.Executable,
			updates.Adapters,
			updates.UniqueId,
			updates.DiskSignature,
		),
		updates,
		columns...,
	)
}

func (r *ClientRepository) UpdateBannedByUserId(userId int, banned bool) (int64, error) {
	result := r.db.Model(&schemas.HardwareInfo{}).
		Where("user_id = ?", userId).
		Update("banned", banned)
	return result.RowsAffected, result.Error
}

func (r *ClientRepository) ByUserHardware(
	userId int,
	adapters string,
	uniqueId string,
	diskSignature string,
) (*schemas.HardwareInfo, error) {
	var client schemas.HardwareInfo
	err := r.db.
		Where(
			"user_id = ? AND adapters = ? AND unique_id = ? AND disk_signature = ?",
			userId,
			adapters,
			uniqueId,
			diskSignature,
		).
		First(&client).Error
	return LookupResult(&client, err)
}

func (r *ClientRepository) ManyByHardware(
	adapters string,
	uniqueId string,
	diskSignature string,
	preload ...string,
) ([]*schemas.HardwareInfo, error) {
	var clients []*schemas.HardwareInfo
	err := Preloaded(r.db, preload).
		Where(
			`(adapters = ? AND NOT EXISTS (SELECT 1 FROM clients_verified WHERE type = ? AND hash = ?))
			 OR (unique_id = ? AND NOT EXISTS (SELECT 1 FROM clients_verified WHERE type = ? AND hash = ?))
			 OR (disk_signature = ? AND NOT EXISTS (SELECT 1 FROM clients_verified WHERE type = ? AND hash = ?))`,
			adapters, constants.HardwareTypeAdapters, adapters,
			uniqueId, constants.HardwareTypeRegistryKey, uniqueId,
			diskSignature, constants.HardwareTypeDiskSignature, diskSignature,
		).
		Find(&clients).Error
	return clients, err
}

func (r *ClientRepository) VerifiedFor(
	adapters string,
	uniqueId string,
	diskSignature string,
) (adaptersVerified, uniqueIdVerified, diskVerified bool, err error) {
	var rows []schemas.HardwareVerified
	err = r.db.
		Where(
			"(type = ? AND hash = ?) OR (type = ? AND hash = ?) OR (type = ? AND hash = ?)",
			constants.HardwareTypeAdapters, adapters,
			constants.HardwareTypeRegistryKey, uniqueId,
			constants.HardwareTypeDiskSignature, diskSignature,
		).
		Find(&rows).Error
	if err != nil {
		return false, false, false, err
	}

	for _, row := range rows {
		switch row.Type {
		case constants.HardwareTypeAdapters:
			adaptersVerified = true
		case constants.HardwareTypeRegistryKey:
			uniqueIdVerified = true
		case constants.HardwareTypeDiskSignature:
			diskVerified = true
		}
	}
	return adaptersVerified, uniqueIdVerified, diskVerified, nil
}

func (r *ClientRepository) CreateVerified(client *schemas.HardwareVerified) error {
	return r.db.Create(client).Error
}

func (r *ClientRepository) DeleteVerified(client *schemas.HardwareVerified) error {
	return r.db.Delete(client).Error
}

func (r *ClientRepository) UpdateVerified(updates *schemas.HardwareVerified, columns ...string) (int64, error) {
	return CommonUpdate(
		r.db.Where("type = ? AND hash = ?", updates.Type, updates.Hash),
		updates,
		columns...,
	)
}

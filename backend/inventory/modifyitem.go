package inventory

import (
	"time"
	"uuid"

	"gorm.io/gorm"
)

func ModifyItem(db *gorm.DB, userId uuid.UUID, item Item, newItem map[string]interface{}, deltaQ int32, action ChangelogAction, description *string) (Item, error) {
	if err := db.Model(&item).Updates(newItem).Error; err != nil {
		return Item{}, err
	}

	log := Changelog{
		UserID:      userId,
		ItemID:      item.ID,
		Quantity:    deltaQ,
		Action:      action,
		ChangeTime:  time.Now(),
		Description: *description}

	if err := db.Create(&log).Error; err != nil {
		return Item{}, err
	}

	// Return item
	if err := db.First(&item, "id = ?", item.ID).Error; err != nil {
		return Item{}, err
	}

	return item, nil
}

package inventory

import (
	"time"
	"uuid"

	"gorm.io/gorm"
)

type Item struct {
	ID               uuid.UUID `gorm:"type:uuid;primaryKey"`
	ItemName         string    `gorm:"not null"`
	Quantity         int32     `gorm:"type:integer;not null"`
	Manufacturer     string    `gorm:"not null"`
	ManufacturerPart string    `gorm:"not null"`
	NeedRequest      bool      `gorm:"default:false"`
	DistributorPart  string    // Digikey or McMaster part number
	DistributorURL   string
	DataSheetURL     string
	Description      string
	DeletedAt        gorm.DeletedAt
}

type Changelog struct {
	ID          int             `gorm:"primaryKey;autoIncrement"`
	UserID      uuid.UUID       `gorm:"type:uuid;not null"`
	ItemID      uuid.UUID       `gorm:"type:uuid;not null"`
	Item        Item            `gorm:"foreignKey:ItemID;references:ID;constraint:OnDelete:RESTRICT"`
	Quantity    int32           `gorm:"type:int;not null"` // change to quantity
	Action      ChangelogAction `gorm:"type:varchar(20);not null"`
	ChangeTime  time.Time       `gorm:"not null"`
	Description string
}

type Request struct {
	ID                       int       `gorm:"primaryKey;autoIncrement"`
	UserID                   uuid.UUID `gorm:"type:uuid;not null"`
	ItemID                   uuid.UUID `gorm:"type:uuid;not null"`
	Item                     Item      `gorm:"foreignKey:ItemID;references:ID;constraint:OnDelete:RESTRICT"`
	OldQuantity              int32     `gorm:"not null"`
	ProposedQuantity         *int32
	Action                   ChangelogAction `gorm:"type:varchar(20);not null"`
	ProposedItemName         *string
	ProposedManufacturer     *string
	ProposedManufacturerPart *string
	ProposedDistributorPart  *string
	ProposedDistributorURL   *string
	ProposedDataSheetURL     *string
	ProposedItemDescription  *string
	ChangeTime               time.Time       `gorm:"not null"`
	Approved                 ApprovedRequest `gorm:"not null"`
	Description              *string
	Closed                   bool `gorm:"default:false"`
}

type ChangelogAction string

const (
	ItemCreated   ChangelogAction = "CREATE"
	ItemTaken     ChangelogAction = "TAKEN"
	ItemAdded     ChangelogAction = "ADDED"
	ItemModified  ChangelogAction = "MODIFIED"
	ItemRequested ChangelogAction = "REQUESTED"
	ItemDeleted   ChangelogAction = "DELETE"
)

type ApprovedRequest string

const (
	RequestApproved ApprovedRequest = "APPROVED"
	RequestDenied   ApprovedRequest = "DENIED"
	RequestPending  ApprovedRequest = "PENDING"
)

type UpdateItemReq struct {
	ItemName         *string `json:"itemName"`
	Quantity         *int32  `json:"quantity"`
	Manufacturer     *string `json:"manufacturer"`
	ManufacturerPart *string `json:"manufacturerPart"`
	DistributorPart  *string `json:"distributorPart"`
	DistributorURL   *string `json:"distributorURL"`
	ItemDescription  *string `json:"itemDescription"`
	DataSheetURL     *string `json:"dataSheetURL"`
	LogDescription   *string `json:"logDescription"`
}

type CreateItemReq struct {
	ItemName         string `json:"itemName" binding:"required"`
	Quantity         *int32 `json:"quantity" binding:"required"`
	Manufacturer     string `json:"manufacturer" binding:"required"`
	ManufacturerPart string `json:"manufacturerPart" binding:"required"`
	NeedRequest      bool   `json:"needRequest"`
	DistributorPart  string `json:"distributorPart"`
	DistributorURL   string `json:"distributorURL"`
	DataSheetURL     string `json:"dataSheetURL"`
	Description      string `json:"description"`
	LogDescription   string `json:"logDescription"`
}

type UpdateRequestForItem struct {
	ChangeAuthorized bool `json:"changeAuthorized"`
}

type ItemDTO struct {
	ItemName     string     `gorm:"not null"`
	ParentID     *uuid.UUID `gorm:"type:uuid;not null"`
	Quantity     int32      `gorm:"type:integer;not null"`
	Manufacturer string     `gorm:"not null"`
}

package models

import "time"

const (
	BookingPending    = "pending"
	BookingHeld       = "held"
	BookingActive     = "active"
	BookingCheckedOut = "checked_out"
	BookingCancelled  = "cancelled"
	BookingDisputed   = "disputed"
	BookingCompleted  = "completed"
)

type Booking struct {
	ID           uint       `json:"id" gorm:"primaryKey"`
	ListingID    uint       `json:"listing_id" gorm:"not null;index"`
	ListingTitle string     `json:"listing_title" gorm:"not null"`
	GuestID      uint       `json:"guest_id" gorm:"not null;index"`
	HostID       uint       `json:"host_id" gorm:"not null;index"`
	DateFrom     time.Time  `json:"date_from" gorm:"type:date;not null"`
	DateTo       time.Time  `json:"date_to" gorm:"type:date;not null"`
	Total        int64      `json:"total" gorm:"not null"`
	Deposit      int64      `json:"deposit" gorm:"not null"`
	Status       string     `json:"status" gorm:"not null;index"`
	CheckedOutAt *time.Time `json:"checked_out_at,omitempty" gorm:"index"`
	CreatedAt    time.Time  `json:"created_at"`
}

type BookingEvent struct {
	ID         uint      `json:"id" gorm:"primaryKey"`
	BookingID  uint      `json:"booking_id" gorm:"not null;index"`
	FromStatus string    `json:"from_status"`
	ToStatus   string    `json:"to_status" gorm:"not null"`
	ActorID    *uint     `json:"actor_id"`
	Action     string    `json:"action" gorm:"not null"`
	Comment    string    `json:"comment"`
	CreatedAt  time.Time `json:"created_at"`
}

type Inspection struct {
	ID        uint              `json:"id" gorm:"primaryKey"`
	BookingID uint              `json:"booking_id" gorm:"not null;uniqueIndex:idx_booking_inspection_type"`
	Type      string            `json:"type" gorm:"not null;uniqueIndex:idx_booking_inspection_type"`
	AuthorID  uint              `json:"author_id" gorm:"not null"`
	CreatedAt time.Time         `json:"created_at"`
	Photos    []InspectionPhoto `json:"photos" gorm:"foreignKey:InspectionID"`
}

type InspectionPhoto struct {
	ID           uint      `json:"id" gorm:"primaryKey"`
	InspectionID uint      `json:"inspection_id" gorm:"not null;uniqueIndex:idx_inspection_room"`
	Room         string    `json:"room" gorm:"not null;uniqueIndex:idx_inspection_room"`
	Note         string    `json:"note"`
	ContentType  string    `json:"-" gorm:"not null"`
	Data         []byte    `json:"-" gorm:"type:bytea;not null"`
	TakenAt      time.Time `json:"taken_at" gorm:"not null"`
}

type DepositDispute struct {
	ID             uint       `json:"id" gorm:"primaryKey"`
	BookingID      uint       `json:"booking_id" gorm:"not null;uniqueIndex"`
	OpenedBy       uint       `json:"opened_by" gorm:"not null"`
	Reason         string     `json:"reason" gorm:"not null"`
	AmountClaimed  int64      `json:"amount_claimed" gorm:"not null"`
	PhotoIDs       []uint     `json:"photo_ids" gorm:"serializer:json;type:jsonb;not null"`
	Status         string     `json:"status" gorm:"not null;index"`
	Resolution     string     `json:"resolution"`
	AmountWithheld int64      `json:"amount_withheld"`
	ResolvedBy     *uint      `json:"resolved_by,omitempty"`
	CreatedAt      time.Time  `json:"created_at"`
	ResolvedAt     *time.Time `json:"resolved_at,omitempty"`
}

type BookingReview struct {
	ID          uint      `json:"id" gorm:"primaryKey"`
	BookingID   uint      `json:"booking_id" gorm:"not null;uniqueIndex:idx_booking_review_author"`
	AuthorID    uint      `json:"author_id" gorm:"not null;uniqueIndex:idx_booking_review_author"`
	TargetID    uint      `json:"target_id" gorm:"not null"`
	Rating      int       `json:"rating" gorm:"not null"`
	Text        string    `json:"text"`
	IsPublished bool      `json:"is_published" gorm:"not null;default:false"`
	CreatedAt   time.Time `json:"created_at"`
}

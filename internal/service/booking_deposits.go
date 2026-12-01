package service

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/Aur4ik/AlaRent/internal/config"
	"github.com/Aur4ik/AlaRent/internal/models"
	"gorm.io/gorm"
)

const reviewWindow = 14 * 24 * time.Hour

type OpenDisputeInput struct {
	Reason        string `json:"reason"`
	AmountClaimed int64  `json:"amount_claimed"`
	PhotoIDs      []uint `json:"photo_ids"`
}

func OpenDepositDispute(id uint, input OpenDisputeInput, actor BookingActor) error {
	reason := strings.TrimSpace(input.Reason)
	if reason == "" || len(reason) > 2000 || input.AmountClaimed <= 0 || len(input.PhotoIDs) == 0 || len(input.PhotoIDs) > len(inspectionRooms) {
		return bookingInput("Укажите причину, сумму и фотографии из акта выезда")
	}
	return config.DB.Transaction(func(tx *gorm.DB) error {
		booking, err := loadBooking(tx, id, true)
		if err != nil {
			return err
		}
		if actor.roleFor(booking) != roleHost {
			return bookingForbidden()
		}
		if input.AmountClaimed > booking.Deposit {
			return bookingInput("Сумма спора превышает залог")
		}
		var count int64
		err = tx.Model(&models.InspectionPhoto{}).Joins("JOIN inspections ON inspections.id = inspection_photos.inspection_id").
			Where("inspections.booking_id = ? AND inspections.type = ? AND inspection_photos.id IN ?",
				id, inspectionCheckout, input.PhotoIDs).Count(&count).Error
		if err != nil {
			return err
		}
		if count != int64(len(input.PhotoIDs)) {
			return bookingInput("Каждое фото должно быть из акта выезда по этой брони")
		}
		now := time.Now().UTC()
		if err := applyBookingTransition(tx, booking, "open_dispute", actor, reason, now); err != nil {
			return err
		}
		return tx.Create(&models.DepositDispute{
			BookingID: id, OpenedBy: actor.ID, Reason: reason, AmountClaimed: input.AmountClaimed,
			PhotoIDs: input.PhotoIDs, Status: "open", CreatedAt: now,
		}).Error
	})
}

type ResolveDisputeInput struct {
	Resolution     string `json:"resolution"`
	AmountWithheld *int64 `json:"amount_withheld"`
}

func ResolveDepositDispute(id uint, input ResolveDisputeInput, actor BookingActor) error {
	if actor.Role != models.RoleModerator {
		return bookingForbidden()
	}
	resolution := strings.TrimSpace(input.Resolution)
	if resolution == "" || len(resolution) > 2000 || input.AmountWithheld == nil || *input.AmountWithheld < 0 {
		return bookingInput("Укажите решение и неотрицательную сумму удержания")
	}
	return config.DB.Transaction(func(tx *gorm.DB) error {
		var dispute models.DepositDispute
		err := tx.First(&dispute, id).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return bookingError(http.StatusNotFound, "Спор не найден")
		}
		if err != nil {
			return err
		}
		booking, err := loadBooking(tx, dispute.BookingID, true)
		if err != nil {
			return err
		}
		if *input.AmountWithheld > dispute.AmountClaimed || *input.AmountWithheld > booking.Deposit {
			return bookingInput("Сумма удержания превышает сумму спора или залога")
		}
		now := time.Now().UTC()
		if err := applyBookingTransition(tx, booking, "resolve", actor, resolution, now); err != nil {
			return err
		}
		return tx.Model(&dispute).Updates(map[string]any{
			"status": "resolved", "resolution": resolution, "amount_withheld": *input.AmountWithheld,
			"resolved_by": actor.ID, "resolved_at": now,
		}).Error
	})
}

type BookingReviewInput struct {
	Rating int    `json:"rating"`
	Text   string `json:"text"`
}

func CreateBookingReview(id uint, input BookingReviewInput, actor BookingActor) error {
	if input.Rating < 1 || input.Rating > 5 || len(input.Text) > 2000 {
		return bookingInput("Укажите оценку от 1 до 5 и короткий комментарий")
	}
	return config.DB.Transaction(func(tx *gorm.DB) error {
		booking, err := loadBooking(tx, id, true)
		if err != nil {
			return err
		}
		role := actor.roleFor(booking)
		if role != roleGuest && role != roleHost {
			return bookingForbidden()
		}
		if booking.CheckedOutAt == nil {
			return bookingConflict("Отзыв можно оставить после выезда")
		}
		var count int64
		if err := tx.Model(&models.BookingReview{}).Where("booking_id = ? AND author_id = ?", id, actor.ID).Count(&count).Error; err != nil {
			return err
		}
		if count > 0 {
			return bookingConflict("Вы уже оставили отзыв по этой брони")
		}
		target := booking.HostID
		if role == roleHost {
			target = booking.GuestID
		}
		if err := tx.Create(&models.BookingReview{
			BookingID: id, AuthorID: actor.ID, TargetID: target, Rating: input.Rating, Text: strings.TrimSpace(input.Text),
		}).Error; err != nil {
			return err
		}
		reviews := tx.Model(&models.BookingReview{}).Where("booking_id = ?", id)
		if err := reviews.Count(&count).Error; err != nil {
			return err
		}
		if count >= 2 || !time.Now().UTC().Before(booking.CheckedOutAt.Add(reviewWindow)) {
			return tx.Model(&models.BookingReview{}).Where("booking_id = ?", id).Update("is_published", true).Error
		}
		return nil
	})
}

func RunBookingMaintenance(ctx context.Context, releaseAfter time.Duration) {
	ticker := time.NewTicker(time.Minute)
	defer ticker.Stop()
	for {
		if err := maintainBookings(config.DB.WithContext(ctx), time.Now().UTC(), releaseAfter); err != nil && ctx.Err() == nil {
			slog.Error("booking maintenance failed", "error", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func maintainBookings(db *gorm.DB, now time.Time, releaseAfter time.Duration) error {
	cutoff := now.Add(-releaseAfter)
	var ids []uint
	if err := db.Model(&models.Booking{}).Where("status = ? AND checked_out_at <= ?", models.BookingCheckedOut, cutoff).
		Pluck("id", &ids).Error; err != nil {
		return err
	}
	var maintenanceErr error
	for _, id := range ids {
		err := db.Transaction(func(tx *gorm.DB) error {
			booking, err := loadBooking(tx, id, true)
			if err != nil {
				return err
			}
			if booking.Status != models.BookingCheckedOut || booking.CheckedOutAt == nil || booking.CheckedOutAt.After(cutoff) {
				return nil
			}
			return applyBookingTransition(tx, booking, "release_deposit", BookingActor{Role: roleSystem}, "Автовозврат залога", now)
		})
		maintenanceErr = errors.Join(maintenanceErr, err)
	}
	err := db.Model(&models.BookingReview{}).Where("NOT is_published AND booking_id IN (?)",
		db.Model(&models.Booking{}).Select("id").Where("checked_out_at <= ?", now.Add(-reviewWindow))).
		Update("is_published", true).Error
	return errors.Join(maintenanceErr, err)
}

package service

import (
	"errors"
	"math"
	"net/http"
	"strings"
	"time"

	"github.com/Aur4ik/AlaRent/internal/config"
	"github.com/Aur4ik/AlaRent/internal/models"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type BookingError struct {
	Status  int
	Message string
}

func (e *BookingError) Error() string { return e.Message }

func bookingError(status int, message string) error {
	return &BookingError{Status: status, Message: message}
}

func bookingConflict(message string) error { return bookingError(http.StatusConflict, message) }
func bookingInput(message string) error    { return bookingError(http.StatusBadRequest, message) }
func bookingForbidden() error {
	return bookingError(http.StatusForbidden, "У вас нет доступа к этому бронированию")
}

type BookingActor struct {
	ID   uint
	Role string
}

func (a BookingActor) roleFor(b models.Booking) string {
	switch {
	case a.Role == roleSystem && a.ID == 0:
		return roleSystem
	case a.ID == b.GuestID:
		return roleGuest
	case a.ID == b.HostID:
		return roleHost
	case a.Role == models.RoleModerator:
		return models.RoleModerator
	default:
		return ""
	}
}

func (a BookingActor) canView(b models.Booking) bool {
	role := a.roleFor(b)
	return role == roleGuest || role == roleHost || (role == models.RoleModerator && b.CheckedOutAt != nil)
}

type CreateBookingInput struct {
	ListingID uint   `json:"listing_id"`
	DateFrom  string `json:"date_from"`
	DateTo    string `json:"date_to"`
}

func parseBookingDates(input CreateBookingInput) (time.Time, time.Time, error) {
	from, fromErr := time.Parse(time.DateOnly, input.DateFrom)
	to, toErr := time.Parse(time.DateOnly, input.DateTo)
	if input.ListingID == 0 || fromErr != nil || toErr != nil || from.Year() == 0 || !to.After(from) {
		return from, to, bookingInput("Выберите квартиру и укажите даты: выезд должен быть после заезда")
	}
	return from, to, nil
}

func CreateBooking(input CreateBookingInput, actor BookingActor) (models.Booking, error) {
	var booking models.Booking
	if actor.Role != models.RoleTenant {
		return booking, bookingError(http.StatusForbidden, "Бронировать жильё может арендатор")
	}
	from, to, err := parseBookingDates(input)
	if err != nil {
		return booking, err
	}

	err = config.DB.Transaction(func(tx *gorm.DB) error {
		// Lock the listing before checking availability so concurrent requests see previous bookings.
		var apartment models.Apartment
		err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&apartment, input.ListingID).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return bookingError(http.StatusNotFound, "Объявление не найдено")
		}
		if err != nil {
			return err
		}
		if apartment.OwnerID == actor.ID {
			return bookingInput("Нельзя забронировать своё объявление")
		}
		var count int64
		if err := tx.Model(&booking).
			Where("listing_id = ? AND status <> ? AND date_from < ? AND date_to > ?",
				apartment.ID, models.BookingCancelled, to.Format(time.DateOnly), from.Format(time.DateOnly)).
			Count(&count).Error; err != nil {
			return err
		}
		if count > 0 {
			return bookingConflict("На эти даты уже есть бронь")
		}
		nights := (to.Unix() - from.Unix()) / 86400
		price := int64(apartment.Price)
		if price <= 0 || price > (math.MaxInt64-29)/nights {
			return bookingInput("Не удалось рассчитать стоимость для этого объявления и периода")
		}
		booking = models.Booking{
			ListingID: apartment.ID, ListingTitle: apartment.Title, GuestID: actor.ID, HostID: apartment.OwnerID,
			DateFrom: from, DateTo: to, Total: (price*nights + 29) / 30, Deposit: price, Status: models.BookingPending,
		}
		if err := tx.Create(&booking).Error; err != nil {
			return err
		}
		return tx.Create(&models.BookingEvent{
			BookingID: booking.ID, ToStatus: booking.Status, ActorID: &actor.ID, Action: "create",
		}).Error
	})
	return booking, err
}

func ListBookings(actor BookingActor) ([]models.Booking, error) {
	bookings := []models.Booking{}
	query := config.DB.Order("bookings.id DESC")
	if actor.Role == models.RoleModerator {
		query = query.Joins("JOIN deposit_disputes ON deposit_disputes.booking_id = bookings.id").
			Where("deposit_disputes.status = ?", "open")
	} else {
		query = query.Where("guest_id = ? OR host_id = ?", actor.ID, actor.ID)
	}
	err := query.Find(&bookings).Error
	return bookings, err
}

func loadBooking(db *gorm.DB, id uint, lock bool) (models.Booking, error) {
	var booking models.Booking
	if lock {
		db = db.Clauses(clause.Locking{Strength: "UPDATE"})
	}
	err := db.First(&booking, id).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return booking, bookingError(http.StatusNotFound, "Бронирование не найдено")
	}
	return booking, err
}

func bookingForViewer(id uint, actor BookingActor) (models.Booking, error) {
	booking, err := loadBooking(config.DB, id, false)
	if err != nil {
		return booking, err
	}
	if !actor.canView(booking) {
		return booking, bookingForbidden()
	}
	if actor.roleFor(booking) == models.RoleModerator {
		var exists int64
		if err := config.DB.Model(&models.DepositDispute{}).Where("booking_id = ?", id).Count(&exists).Error; err != nil {
			return booking, err
		}
		if exists == 0 {
			return booking, bookingForbidden()
		}
	}
	return booking, nil
}

func bookingEvents(id uint) ([]models.BookingEvent, error) {
	events := []models.BookingEvent{}
	err := config.DB.Where("booking_id = ?", id).Order("id").Find(&events).Error
	return events, err
}

func GetBookingEvents(id uint, actor BookingActor) ([]models.BookingEvent, error) {
	if _, err := bookingForViewer(id, actor); err != nil {
		return nil, err
	}
	return bookingEvents(id)
}

type BookingDetail struct {
	models.Booking
	Role        string                 `json:"role"`
	Actions     []string               `json:"actions"`
	Rooms       []string               `json:"rooms"`
	Inspections []models.Inspection    `json:"inspections"`
	Events      []models.BookingEvent  `json:"events"`
	Dispute     *models.DepositDispute `json:"dispute,omitempty"`
	Reviews     []models.BookingReview `json:"reviews"`
}

func GetBooking(id uint, actor BookingActor) (BookingDetail, error) {
	booking, err := bookingForViewer(id, actor)
	if err != nil {
		return BookingDetail{}, err
	}
	detail := BookingDetail{
		Booking: booking, Role: actor.roleFor(booking), Actions: []string{},
		Rooms: inspectionRooms, Reviews: []models.BookingReview{},
	}
	detail.Inspections, err = bookingInspections(config.DB, id)
	if err != nil {
		return detail, err
	}
	counts := map[string]int{}
	for _, inspection := range detail.Inspections {
		counts[inspection.Type] = len(inspection.Photos)
	}
	for _, rule := range bookingTransitions {
		if rule.validate(booking.Status, detail.Role, counts) == nil {
			detail.Actions = append(detail.Actions, rule.action)
		}
	}
	detail.Events, err = bookingEvents(id)
	if err != nil {
		return detail, err
	}
	var dispute models.DepositDispute
	err = config.DB.Where("booking_id = ?", id).First(&dispute).Error
	if err == nil {
		detail.Dispute = &dispute
	} else if !errors.Is(err, gorm.ErrRecordNotFound) {
		return detail, err
	}
	if detail.Role != models.RoleModerator {
		deadlinePassed := booking.CheckedOutAt != nil && !time.Now().UTC().Before(booking.CheckedOutAt.Add(reviewWindow))
		query := config.DB.Where("booking_id = ?", id)
		if !deadlinePassed {
			query = query.Where("is_published OR author_id = ?", actor.ID)
		}
		err = query.Order("id").Find(&detail.Reviews).Error
		if err != nil {
			return detail, err
		}
		// Reads also honor the deadline between scheduled publication runs.
		if deadlinePassed {
			for i := range detail.Reviews {
				detail.Reviews[i].IsPublished = true
			}
		}
	}
	return detail, nil
}

func ApplyBookingAction(id uint, action string, actor BookingActor) error {
	switch action {
	case "hold", "cancel", "checkin", "checkout", "release_deposit":
		return config.DB.Transaction(func(tx *gorm.DB) error {
			booking, err := loadBooking(tx, id, true)
			if err != nil {
				return err
			}
			role := actor.roleFor(booking)
			if role != roleGuest && role != roleHost {
				return bookingForbidden()
			}
			return applyBookingTransition(tx, booking, action, actor, "", time.Now().UTC())
		})
	default:
		return bookingConflict("Неизвестное действие или нужны данные спора")
	}
}

func applyBookingTransition(tx *gorm.DB, booking models.Booking, action string, actor BookingActor, comment string, now time.Time) error {
	for _, rule := range bookingTransitions {
		if rule.action != action {
			continue
		}
		counts := map[string]int{}
		if rule.inspection != "" && contains(rule.from, booking.Status) && contains(rule.roles, actor.roleFor(booking)) {
			var count int64
			err := tx.Model(&models.InspectionPhoto{}).Joins("JOIN inspections ON inspections.id = inspection_photos.inspection_id").
				Where("inspections.booking_id = ? AND inspections.type = ?", booking.ID, rule.inspection).Count(&count).Error
			if err != nil {
				return err
			}
			counts[rule.inspection] = int(count)
		}
		if err := rule.validate(booking.Status, actor.roleFor(booking), counts); err != nil {
			return bookingConflict(err.Error())
		}
		from := booking.Status
		fields := map[string]any{"status": rule.to}
		if rule.to == models.BookingCheckedOut {
			fields["checked_out_at"] = now
		}
		if err := tx.Model(&booking).Updates(fields).Error; err != nil {
			return err
		}
		var actorID *uint
		if actor.ID != 0 {
			actorID = &actor.ID
		}
		return tx.Create(&models.BookingEvent{
			BookingID: booking.ID, FromStatus: from, ToStatus: rule.to,
			ActorID: actorID, Action: action, Comment: strings.TrimSpace(comment), CreatedAt: now,
		}).Error
	}
	return bookingConflict("Неизвестное действие")
}

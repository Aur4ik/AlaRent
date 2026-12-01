package service

import (
	"errors"

	"github.com/Aur4ik/AlaRent/internal/models"
)

const (
	roleGuest  = "guest"
	roleHost   = "host"
	roleSystem = "system"

	inspectionCheckin   = "checkin"
	inspectionCheckout  = "checkout"
	minInspectionPhotos = 3
)

var (
	errBookingTransition = errors.New("Это действие недоступно на текущем этапе бронирования")
	errBookingRole       = errors.New("Эта роль не может выполнить действие")
	errBookingInspection = errors.New("Сначала добавьте фотоакт с фотографиями минимум трёх помещений")
)

type bookingTransition struct {
	action     string
	from       []string
	to         string
	roles      []string
	inspection string
}

var bookingTransitions = []bookingTransition{
	{"hold", []string{models.BookingPending}, models.BookingHeld, []string{roleGuest}, ""},
	{"cancel", []string{models.BookingPending, models.BookingHeld}, models.BookingCancelled, []string{roleGuest, roleHost}, ""},
	{"checkin", []string{models.BookingHeld}, models.BookingActive, []string{roleGuest}, inspectionCheckin},
	{"checkout", []string{models.BookingActive}, models.BookingCheckedOut, []string{roleGuest}, inspectionCheckout},
	{"release_deposit", []string{models.BookingCheckedOut}, models.BookingCompleted, []string{roleHost, roleSystem}, ""},
	{"open_dispute", []string{models.BookingCheckedOut}, models.BookingDisputed, []string{roleHost}, ""},
	{"resolve", []string{models.BookingDisputed}, models.BookingCompleted, []string{models.RoleModerator}, ""},
}

func (t bookingTransition) validate(status, role string, photos map[string]int) error {
	if !contains(t.from, status) {
		return errBookingTransition
	}
	if !contains(t.roles, role) {
		return errBookingRole
	}
	if t.inspection != "" && photos[t.inspection] < minInspectionPhotos {
		return errBookingInspection
	}
	return nil
}

func contains(values []string, value string) bool {
	for _, candidate := range values {
		if candidate == value {
			return true
		}
	}
	return false
}

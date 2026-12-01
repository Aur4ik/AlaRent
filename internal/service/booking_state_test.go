package service

import (
	"errors"
	"testing"

	"github.com/Aur4ik/AlaRent/internal/models"
)

func TestBookingTransitions(t *testing.T) {
	tests := []struct {
		name   string
		action string
		from   string
		role   string
		photos map[string]int
		to     string
		err    error
	}{
		{name: "hold", action: "hold", from: models.BookingPending, role: roleGuest, to: models.BookingHeld},
		{name: "guest cancels pending", action: "cancel", from: models.BookingPending, role: roleGuest, to: models.BookingCancelled},
		{name: "host cancels held", action: "cancel", from: models.BookingHeld, role: roleHost, to: models.BookingCancelled},
		{name: "checkin", action: "checkin", from: models.BookingHeld, role: roleGuest, photos: map[string]int{inspectionCheckin: 3}, to: models.BookingActive},
		{name: "checkout", action: "checkout", from: models.BookingActive, role: roleGuest, photos: map[string]int{inspectionCheckout: 3}, to: models.BookingCheckedOut},
		{name: "host returns deposit", action: "release_deposit", from: models.BookingCheckedOut, role: roleHost, to: models.BookingCompleted},
		{name: "system returns deposit", action: "release_deposit", from: models.BookingCheckedOut, role: roleSystem, to: models.BookingCompleted},
		{name: "opens dispute", action: "open_dispute", from: models.BookingCheckedOut, role: roleHost, to: models.BookingDisputed},
		{name: "resolves dispute", action: "resolve", from: models.BookingDisputed, role: models.RoleModerator, to: models.BookingCompleted},
		{name: "wrong status", action: "checkout", from: models.BookingPending, role: roleGuest, err: errBookingTransition},
		{name: "wrong role", action: "resolve", from: models.BookingDisputed, role: roleHost, err: errBookingRole},
		{name: "wrong act", action: "checkin", from: models.BookingHeld, role: roleGuest, photos: map[string]int{inspectionCheckout: 5}, err: errBookingInspection},
		{name: "too few photos", action: "checkout", from: models.BookingActive, role: roleGuest, photos: map[string]int{inspectionCheckout: 2}, err: errBookingInspection},
		{name: "no automatic return during dispute", action: "release_deposit", from: models.BookingDisputed, role: roleSystem, err: errBookingTransition},
	}
	rules := map[string]bookingTransition{}
	for _, rule := range bookingTransitions {
		rules[rule.action] = rule
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			rule, ok := rules[tc.action]
			if !ok {
				t.Fatalf("missing rule for %q", tc.action)
			}
			if err := rule.validate(tc.from, tc.role, tc.photos); !errors.Is(err, tc.err) {
				t.Fatalf("validate = %v, want %v", err, tc.err)
			}
			if tc.err == nil && rule.to != tc.to {
				t.Fatalf("destination = %q, want %q", rule.to, tc.to)
			}
		})
	}
}

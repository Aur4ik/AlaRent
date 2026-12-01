package service

import (
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/Aur4ik/AlaRent/internal/config"
	"github.com/Aur4ik/AlaRent/internal/models"
	"gorm.io/gorm"
)

var inspectionRooms = []string{"Прихожая", "Комната", "Кухня", "Санузел", "Балкон"}

func bookingInspections(db *gorm.DB, id uint) ([]models.Inspection, error) {
	inspections := []models.Inspection{}
	err := db.Where("booking_id = ?", id).Order("id").
		Preload("Photos", func(db *gorm.DB) *gorm.DB { return db.Omit("data").Order("id") }).
		Find(&inspections).Error
	return inspections, err
}

func CreateInspection(id uint, kind string, photos []models.InspectionPhoto, actor BookingActor) error {
	expected := map[string]string{inspectionCheckin: models.BookingHeld, inspectionCheckout: models.BookingActive}
	requiredStatus, ok := expected[kind]
	if !ok {
		return bookingInput("Выберите акт заселения или выезда")
	}
	if len(photos) < minInspectionPhotos || len(photos) > len(inspectionRooms) {
		return bookingInput("Добавьте фотографии минимум трёх разных помещений")
	}
	now := time.Now().UTC()
	seen := map[string]bool{}
	for i := range photos {
		photo := &photos[i]
		if !contains(inspectionRooms, photo.Room) || seen[photo.Room] || len(photo.Data) == 0 || len(photo.Note) > 1000 {
			return bookingInput("Проверьте комнаты, фотографии и заметки")
		}
		seen[photo.Room] = true
		photo.Note = strings.TrimSpace(photo.Note)
		photo.TakenAt = now
	}

	return config.DB.Transaction(func(tx *gorm.DB) error {
		booking, err := loadBooking(tx, id, true)
		if err != nil {
			return err
		}
		if actor.roleFor(booking) != roleGuest {
			return bookingForbidden()
		}
		if booking.Status != requiredStatus {
			return bookingConflict("Фотоакт недоступен на текущем этапе бронирования")
		}
		var count int64
		if err := tx.Model(&models.Inspection{}).Where("booking_id = ? AND type = ?", id, kind).Count(&count).Error; err != nil {
			return err
		}
		if count > 0 {
			return bookingConflict("Этот фотоакт уже сохранён")
		}
		return tx.Create(&models.Inspection{BookingID: id, AuthorID: actor.ID, Type: kind, Photos: photos}).Error
	})
}

type InspectionPair struct {
	Room     string                  `json:"room"`
	Checkin  *models.InspectionPhoto `json:"checkin"`
	Checkout *models.InspectionPhoto `json:"checkout"`
}

func CompareInspections(id uint, actor BookingActor) ([]InspectionPair, error) {
	if _, err := bookingForViewer(id, actor); err != nil {
		return nil, err
	}
	inspections, err := bookingInspections(config.DB, id)
	if err != nil {
		return nil, err
	}
	pairs := make([]InspectionPair, 0, len(inspectionRooms))
	for _, room := range inspectionRooms {
		pair := InspectionPair{Room: room}
		for _, inspection := range inspections {
			for _, photo := range inspection.Photos {
				if photo.Room == room {
					if inspection.Type == inspectionCheckin {
						pair.Checkin = &photo
					} else {
						pair.Checkout = &photo
					}
				}
			}
		}
		pairs = append(pairs, pair)
	}
	return pairs, nil
}

func GetInspectionPhoto(id, photoID uint, actor BookingActor) (models.InspectionPhoto, error) {
	var photo models.InspectionPhoto
	if _, err := bookingForViewer(id, actor); err != nil {
		return photo, err
	}
	err := config.DB.Joins("JOIN inspections ON inspections.id = inspection_photos.inspection_id").
		Where("inspections.booking_id = ? AND inspection_photos.id = ?", id, photoID).First(&photo).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return photo, bookingError(http.StatusNotFound, "Фотография не найдена")
	}
	return photo, err
}

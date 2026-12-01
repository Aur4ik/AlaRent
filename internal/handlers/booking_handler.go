package handler

import (
	"bytes"
	"errors"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"strings"

	"github.com/Aur4ik/AlaRent/internal/models"
	"github.com/Aur4ik/AlaRent/internal/service"
	"github.com/gin-gonic/gin"
)

func bookingActor(c *gin.Context) service.BookingActor {
	return service.BookingActor{ID: uint(c.GetInt("user_id")), Role: c.GetString("role")}
}

func writeBookingResult(c *gin.Context, status int, value any, err error) {
	if err == nil {
		if status == http.StatusNoContent {
			c.Status(status)
		} else {
			c.JSON(status, value)
		}
		return
	}
	var issue *service.BookingError
	if errors.As(err, &issue) {
		c.JSON(issue.Status, gin.H{"error": issue.Message})
		return
	}
	slog.Error("booking request failed", "error", err)
	c.JSON(http.StatusInternalServerError, gin.H{"error": "Не удалось выполнить операцию с бронированием"})
}

func bookingParam(c *gin.Context, key string) (uint, bool) {
	id, err := strconv.ParseUint(c.Param(key), 10, 63)
	if err != nil || id == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Некорректный идентификатор"})
		return 0, false
	}
	return uint(id), true
}

func bindBookingJSON(c *gin.Context, input any) bool {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 16<<10)
	if err := c.ShouldBindJSON(input); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Проверьте данные формы"})
		return false
	}
	return true
}

func CreateBooking(c *gin.Context) {
	var input service.CreateBookingInput
	if bindBookingJSON(c, &input) {
		value, err := service.CreateBooking(input, bookingActor(c))
		writeBookingResult(c, http.StatusCreated, value, err)
	}
}

func ListBookings(c *gin.Context) {
	value, err := service.ListBookings(bookingActor(c))
	writeBookingResult(c, http.StatusOK, value, err)
}

func GetBooking(c *gin.Context) {
	if id, ok := bookingParam(c, "id"); ok {
		value, err := service.GetBooking(id, bookingActor(c))
		writeBookingResult(c, http.StatusOK, value, err)
	}
}

func GetBookingEvents(c *gin.Context) {
	if id, ok := bookingParam(c, "id"); ok {
		value, err := service.GetBookingEvents(id, bookingActor(c))
		writeBookingResult(c, http.StatusOK, value, err)
	}
}

func ApplyBookingAction(c *gin.Context) {
	if id, ok := bookingParam(c, "id"); ok {
		err := service.ApplyBookingAction(id, c.Param("action"), bookingActor(c))
		writeBookingResult(c, http.StatusNoContent, nil, err)
	}
}

func CreateInspection(c *gin.Context) {
	id, ok := bookingParam(c, "id")
	if !ok {
		return
	}
	const maxPhotoSize = 4 << 20
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 5*maxPhotoSize+(64<<10))
	form, err := c.MultipartForm()
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Не удалось прочитать фотоакт. Каждое фото должно быть до 4 МБ"})
		return
	}
	defer form.RemoveAll()

	photos := make([]models.InspectionPhoto, 0, len(form.File))
	for field, files := range form.File {
		room, isPhoto := strings.CutPrefix(field, "photo:")
		if !isPhoto || room == "" || len(files) != 1 || files[0].Size > maxPhotoSize || len(photos) >= 5 {
			c.JSON(http.StatusBadRequest, gin.H{"error": "Допустимо одно фото до 4 МБ на помещение"})
			return
		}
		file, err := files[0].Open()
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "Не удалось открыть фотографию"})
			return
		}
		data, err := io.ReadAll(io.LimitReader(file, maxPhotoSize+1))
		file.Close()
		cfg, format, decodeErr := image.DecodeConfig(bytes.NewReader(data))
		if err != nil || len(data) > maxPhotoSize || decodeErr != nil || cfg.Width < 1 || cfg.Height < 1 ||
			cfg.Width > 10000 || cfg.Height > 10000 || (format != "jpeg" && format != "png") {
			c.JSON(http.StatusBadRequest, gin.H{"error": "Выберите JPEG или PNG до 4 МБ и 10 000 пикселей по каждой стороне"})
			return
		}
		photos = append(photos, models.InspectionPhoto{
			Room: room, Note: c.PostForm("note:" + room), ContentType: "image/" + format, Data: data,
		})
	}
	err = service.CreateInspection(id, c.PostForm("type"), photos, bookingActor(c))
	writeBookingResult(c, http.StatusNoContent, nil, err)
}

func CompareInspections(c *gin.Context) {
	if id, ok := bookingParam(c, "id"); ok {
		value, err := service.CompareInspections(id, bookingActor(c))
		writeBookingResult(c, http.StatusOK, value, err)
	}
}

func GetInspectionPhoto(c *gin.Context) {
	id, ok := bookingParam(c, "id")
	if !ok {
		return
	}
	photoID, ok := bookingParam(c, "photo")
	if !ok {
		return
	}
	photo, err := service.GetInspectionPhoto(id, photoID, bookingActor(c))
	if err != nil {
		writeBookingResult(c, 0, nil, err)
		return
	}
	c.Header("Cache-Control", "private, no-store")
	c.Header("X-Content-Type-Options", "nosniff")
	c.Data(http.StatusOK, photo.ContentType, photo.Data)
}

func OpenDepositDispute(c *gin.Context) {
	id, ok := bookingParam(c, "id")
	var input service.OpenDisputeInput
	if ok && bindBookingJSON(c, &input) {
		err := service.OpenDepositDispute(id, input, bookingActor(c))
		writeBookingResult(c, http.StatusNoContent, nil, err)
	}
}

func ResolveDepositDispute(c *gin.Context) {
	id, ok := bookingParam(c, "id")
	var input service.ResolveDisputeInput
	if ok && bindBookingJSON(c, &input) {
		err := service.ResolveDepositDispute(id, input, bookingActor(c))
		writeBookingResult(c, http.StatusNoContent, nil, err)
	}
}

func CreateBookingReview(c *gin.Context) {
	id, ok := bookingParam(c, "id")
	var input service.BookingReviewInput
	if ok && bindBookingJSON(c, &input) {
		err := service.CreateBookingReview(id, input, bookingActor(c))
		writeBookingResult(c, http.StatusNoContent, nil, err)
	}
}

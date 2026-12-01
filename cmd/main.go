package main

import (
	"context"
	"log"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/joho/godotenv"

	"github.com/Aur4ik/AlaRent/internal/config"
	"github.com/Aur4ik/AlaRent/internal/routes"
	"github.com/Aur4ik/AlaRent/internal/service"
)

func main() {
	if err := godotenv.Load(); err != nil {
		log.Println("Warning: .env file not found, using environment variables")
	}

	config.ConnectDB()
	releaseAfter := 48 * time.Hour
	if value := os.Getenv("BOOKING_AUTO_RELEASE_MINUTES"); value != "" {
		minutes, err := strconv.ParseInt(value, 10, 32)
		if err != nil || minutes <= 0 {
			log.Fatal("BOOKING_AUTO_RELEASE_MINUTES must be a positive integer")
		}
		releaseAfter = time.Duration(minutes) * time.Minute
	}
	go service.RunBookingMaintenance(context.Background(), releaseAfter)

	r := gin.Default()
	r.Use(corsMiddleware())
	routes.SetupRoutes(r)

	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}

	if err := r.Run("0.0.0.0:" + port); err != nil {
		log.Fatalf("Failed to start server: %v", err)
	}
}

func corsMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		origin := c.GetHeader("Origin")

		if isAllowedOrigin(origin) {
			c.Header("Access-Control-Allow-Origin", origin)
			c.Header("Vary", "Origin")
			c.Header("Access-Control-Allow-Methods", "GET,POST,PATCH,DELETE,OPTIONS")
			c.Header("Access-Control-Allow-Headers", "Authorization,Content-Type")
		}

		if c.Request.Method == "OPTIONS" {
			c.AbortWithStatus(204)
			return
		}

		c.Next()
	}
}

func isAllowedOrigin(origin string) bool {
	if origin == "" {
		return false
	}

	frontendURL := strings.TrimRight(os.Getenv("FRONTEND_URL"), "/")
	origin = strings.TrimRight(origin, "/")

	if origin == frontendURL ||
		origin == "http://localhost:5173" ||
		origin == "http://127.0.0.1:5173" {
		return true
	}

	return strings.HasPrefix(origin, "https://") && strings.HasSuffix(origin, ".vercel.app")
}

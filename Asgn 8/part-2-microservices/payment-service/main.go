package main

import (
	"fmt"
	"log"
	"os"

	"github.com/gin-gonic/gin"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

var (
	db          *gorm.DB
	secret      []byte
	coreURL     string
	internalKey string
)

func getEnv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func main() {
	dsn := fmt.Sprintf(
		"host=%s user=%s password=%s dbname=%s port=%s sslmode=disable",
		getEnv("DB_HOST", "localhost"),
		getEnv("DB_USER", "postgres"),
		getEnv("DB_PASSWORD", "postgres"),
		getEnv("DB_NAME", "payment"),
		getEnv("DB_PORT", "5432"),
	)
	secret = []byte(getEnv("JWT_SECRET", "dev-only-secret-change-me"))
	coreURL = getEnv("CORE_URL", "http://localhost:8081")
	internalKey = getEnv("INTERNAL_KEY", "dev-only-internal-key")

	var err error
	db, err = gorm.Open(postgres.Open(dsn), &gorm.Config{})
	if err != nil {
		log.Fatalf("failed to connect to database: %v", err)
	}
	if err := db.AutoMigrate(&Payment{}); err != nil {
		log.Fatalf("auto-migrate failed: %v", err)
	}
	go expirePaymentsJob()

	router := gin.Default()
	auth := router.Group("/api/v1", authMiddleware)
	auth.POST("/transactions/pay", payHandler)
	auth.POST("/transactions/pay/:id/confirm", confirmPaymentHandler)

	if err := router.Run(":" + getEnv("PORT", "8082")); err != nil {
		log.Fatalf("failed to start server: %v", err)
	}
}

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
	db     *gorm.DB
	secret []byte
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
		getEnv("DB_NAME", "core"),
		getEnv("DB_PORT", "5432"),
	)
	secret = []byte(getEnv("JWT_SECRET", "dev-only-secret-change-me"))

	var err error
	db, err = gorm.Open(postgres.Open(dsn), &gorm.Config{TranslateError: true})
	if err != nil {
		log.Fatalf("failed to connect to database: %v", err)
	}
	if err := db.AutoMigrate(&User{}, &Wallet{}, &Transaction{}); err != nil {
		log.Fatalf("auto-migrate failed: %v", err)
	}

	connectRabbit(getEnv("RABBITMQ_URL", "amqp://guest:guest@localhost:5672/"))
	go consume(statusQueue, handleStatus)
	go expirePaymentsJob()

	router := gin.Default()
	api := router.Group("/api/v1")
	api.POST("/users/register", registerHandler)
	api.POST("/users/login", loginHandler)

	auth := api.Group("", authMiddleware)
	auth.GET("/wallet/balance", balanceHandler)
	auth.POST("/transactions/topup", topUpHandler)
	auth.POST("/transactions/transfer", transferHandler)
	auth.POST("/transactions/pay", payHandler)
	auth.GET("/transactions/pay/:id", paymentStatusHandler)
	auth.GET("/transactions/history", historyHandler)

	if err := router.Run(":" + getEnv("PORT", "8080")); err != nil {
		log.Fatalf("failed to start server: %v", err)
	}
}

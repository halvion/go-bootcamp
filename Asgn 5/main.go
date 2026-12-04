package main

import (
	"fmt"
	"log"
	"math/rand/v2"
	"net/http"
	"os"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

type URLMapping struct {
	ID        uint      `gorm:"primaryKey"`
	ShortCode string    `gorm:"size:10;not null;uniqueIndex"`
	LongURL   string    `gorm:"type:text;not null;index"`
	CreatedAt time.Time `gorm:"autoCreateTime"`
	ExpiresAt *time.Time
}

type URLClick struct {
	ID        uint      `gorm:"primaryKey"`
	MappingID uint      `gorm:"not null;index"`
	ClickedAt time.Time `gorm:"autoCreateTime"`
	IPAddress string    `gorm:"size:45"`
	UserAgent string    `gorm:"type:text"`
}

type shortenRequest struct {
	LongURL   string     `json:"long_url" binding:"required,url"`
	ExpiresAt *time.Time `json:"expires_at"`
}

const alphabet = "0123456789abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ"

var (
	db         *gorm.DB
	baseDomain string
)

func getEnv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func randomCode() string {
	b := make([]byte, 6)
	for i := range b {
		b[i] = alphabet[rand.IntN(len(alphabet))]
	}
	return string(b)
}

func notExpired() *gorm.DB {
	return db.Where("expires_at IS NULL OR expires_at > now()")
}

func shortenHandler(c *gin.Context) {
	var req shortenRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid request payload"})
		return
	}

	var existing URLMapping
	if err := notExpired().Where("long_url = ?", req.LongURL).First(&existing).Error; err == nil {
		c.JSON(http.StatusOK, gin.H{"short_url": baseDomain + "/" + existing.ShortCode, "short_code": existing.ShortCode})
		return
	}

	mapping := URLMapping{LongURL: req.LongURL, ExpiresAt: req.ExpiresAt}
	for range 5 {
		mapping.ShortCode = randomCode()
		if err := db.Create(&mapping).Error; err == nil {
			c.JSON(http.StatusCreated, gin.H{"short_url": baseDomain + "/" + mapping.ShortCode, "short_code": mapping.ShortCode})
			return
		}
	}
	c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to store URL mapping"})
}

func redirectHandler(c *gin.Context) {
	var mapping URLMapping
	if err := notExpired().Where("short_code = ?", c.Param("code")).First(&mapping).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "Not Found"})
		return
	}

	click := URLClick{MappingID: mapping.ID, IPAddress: c.ClientIP(), UserAgent: c.Request.UserAgent()}
	if err := db.Create(&click).Error; err != nil {
		log.Printf("failed to log click: %v", err)
	}

	c.Redirect(http.StatusFound, mapping.LongURL)
}

func statsHandler(c *gin.Context) {
	var mapping URLMapping
	if err := db.Where("short_code = ?", c.Param("code")).First(&mapping).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "Not Found"})
		return
	}

	var total, unique int64
	db.Model(&URLClick{}).Where("mapping_id = ?", mapping.ID).Count(&total)
	db.Model(&URLClick{}).Where("mapping_id = ?", mapping.ID).Distinct("ip_address").Count(&unique)

	c.JSON(http.StatusOK, gin.H{
		"short_code":    mapping.ShortCode,
		"long_url":      mapping.LongURL,
		"total_clicks":  total,
		"unique_clicks": unique,
	})
}

func main() {
	dsn := fmt.Sprintf(
		"host=%s user=%s password=%s dbname=%s port=%s sslmode=disable",
		getEnv("DB_HOST", "localhost"),
		getEnv("DB_USER", "postgres"),
		getEnv("DB_PASSWORD", "postgres"),
		getEnv("DB_NAME", "shortener"),
		getEnv("DB_PORT", "5432"),
	)

	var err error
	db, err = gorm.Open(postgres.Open(dsn), &gorm.Config{})
	if err != nil {
		log.Fatalf("failed to connect to database: %v", err)
	}
	if err := db.AutoMigrate(&URLMapping{}, &URLClick{}); err != nil {
		log.Fatalf("auto-migrate failed: %v", err)
	}

	port := getEnv("PORT", "8080")
	baseDomain = getEnv("BASE_DOMAIN", "http://localhost:"+port)

	router := gin.Default()
	router.POST("/shorten", shortenHandler)
	router.GET("/:code", redirectHandler)
	router.GET("/:code/stats", statsHandler)

	if err := router.Run(":" + port); err != nil {
		log.Fatalf("failed to start server: %v", err)
	}
}

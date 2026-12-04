package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

type User struct {
	ID       string `gorm:"type:varchar(255);primaryKey"`
	Name     string `gorm:"not null"`
	Username string `gorm:"uniqueIndex;not null"`
	Password string `gorm:"not null"`
}

type AccessToken struct {
	ID        string    `gorm:"type:varchar(255);primaryKey"`
	UserID    string    `gorm:"type:varchar(255);not null;index"`
	User      User      `gorm:"constraint:OnDelete:CASCADE" json:"-"`
	Revoked   int8      `gorm:"type:smallint;not null;default:0"`
	ExpiresAt time.Time `gorm:"type:timestamptz;not null"`
}

type claims struct {
	ID string `json:"id"`
	jwt.RegisteredClaims
}

type loginRequest struct {
	Username string `json:"username" binding:"required"`
	Password string `json:"password" binding:"required"`
}

var (
	db     *gorm.DB
	rdb    *redis.Client
	ctx    = context.Background()
	secret []byte
)

func getEnv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func seedUsers() {
	seed := []User{
		{Name: "User 1", Username: "user1", Password: "StrongPassword"},
		{Name: "User 2", Username: "user2", Password: "AnotherStrongPassword"},
	}

	for _, u := range seed {
		err := db.Where("username = ?", u.Username).First(&User{}).Error
		if !errors.Is(err, gorm.ErrRecordNotFound) {
			continue
		}
		hash, err := bcrypt.GenerateFromPassword([]byte(u.Password), 10)
		if err != nil {
			log.Fatal(err)
		}
		u.ID = uuid.NewString()
		u.Password = string(hash)
		if err := db.Create(&u).Error; err != nil {
			log.Fatal(err)
		}
	}
}

func tokenKey(id string) string {
	return "token:" + id
}

func cacheToken(token AccessToken) {
	data, _ := json.Marshal(token)
	if err := rdb.Set(ctx, tokenKey(token.ID), data, time.Until(token.ExpiresAt)).Err(); err != nil {
		log.Printf("redis set: %v", err)
	}
}

func findToken(id string) (AccessToken, bool) {
	var token AccessToken
	if data, err := rdb.Get(ctx, tokenKey(id)).Bytes(); err == nil && json.Unmarshal(data, &token) == nil {
		return token, true
	}

	if err := db.First(&token, "id = ?", id).Error; err != nil {
		return token, false
	}
	cacheToken(token)
	return token, true
}

func unauthorized(c *gin.Context) {
	c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "Unauthorized"})
}

func authMiddleware(c *gin.Context) {
	tokenString, found := strings.CutPrefix(c.GetHeader("Authorization"), "Bearer ")
	if !found || tokenString == "" {
		unauthorized(c)
		return
	}

	var cl claims
	_, err := jwt.ParseWithClaims(
		tokenString,
		&cl,
		func(t *jwt.Token) (any, error) { return secret, nil },
		jwt.WithValidMethods([]string{"HS256"}),
		jwt.WithExpirationRequired(),
	)
	if err != nil {
		unauthorized(c)
		return
	}

	token, ok := findToken(cl.ID)
	if !ok || token.Revoked == 1 || time.Now().After(token.ExpiresAt) {
		unauthorized(c)
		return
	}

	c.Set("token", token)
	c.Next()
}

func loginHandler(c *gin.Context) {
	var req loginRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "username and password are required"})
		return
	}

	var user User
	err := db.Where("username = ?", req.Username).First(&user).Error
	if err != nil || bcrypt.CompareHashAndPassword([]byte(user.Password), []byte(req.Password)) != nil {
		unauthorized(c)
		return
	}

	token := AccessToken{ID: uuid.NewString(), UserID: user.ID, ExpiresAt: time.Now().Add(time.Hour)}
	if err := db.Create(&token).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "could not create token"})
		return
	}
	cacheToken(token)

	signed, err := jwt.NewWithClaims(jwt.SigningMethodHS256, claims{
		ID:               token.ID,
		RegisteredClaims: jwt.RegisteredClaims{ExpiresAt: jwt.NewNumericDate(token.ExpiresAt)},
	}).SignedString(secret)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "could not create token"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"accessToken": signed})
}

func meHandler(c *gin.Context) {
	token := c.MustGet("token").(AccessToken)

	var user User
	if err := db.First(&user, "id = ?", token.UserID).Error; err != nil {
		unauthorized(c)
		return
	}

	c.JSON(http.StatusOK, gin.H{"id": user.ID, "username": user.Username, "name": user.Name})
}

func logoutHandler(c *gin.Context) {
	token := c.MustGet("token").(AccessToken)

	if err := db.Model(&AccessToken{}).Where("id = ?", token.ID).Update("revoked", 1).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "could not revoke token"})
		return
	}
	if err := rdb.Del(ctx, tokenKey(token.ID)).Err(); err != nil {
		log.Printf("redis del: %v", err)
	}

	c.JSON(http.StatusOK, gin.H{"message": "logged out"})
}

func main() {
	dsn := fmt.Sprintf(
		"host=%s user=%s password=%s dbname=%s port=%s sslmode=disable",
		getEnv("DB_HOST", "localhost"),
		getEnv("DB_USER", "postgres"),
		getEnv("DB_PASSWORD", "postgres"),
		getEnv("DB_NAME", "auth"),
		getEnv("DB_PORT", "5432"),
	)
	secret = []byte(getEnv("JWT_SECRET", "dev-only-secret-change-me"))

	var err error
	db, err = gorm.Open(postgres.Open(dsn), &gorm.Config{})
	if err != nil {
		log.Fatalf("failed to connect to database: %v", err)
	}
	if err := db.AutoMigrate(&User{}, &AccessToken{}); err != nil {
		log.Fatalf("auto-migrate failed: %v", err)
	}
	seedUsers()

	rdb = redis.NewClient(&redis.Options{Addr: getEnv("REDIS_ADDR", "localhost:6379")})
	if err := rdb.Ping(ctx).Err(); err != nil {
		log.Fatalf("failed to connect to redis: %v", err)
	}

	router := gin.Default()
	auth := router.Group("/api/auth")
	auth.POST("/login", loginHandler)
	auth.GET("/me", authMiddleware, meHandler)
	auth.GET("/logout", authMiddleware, logoutHandler)

	if err := router.Run(":" + getEnv("PORT", "8080")); err != nil {
		log.Fatalf("failed to start server: %v", err)
	}
}

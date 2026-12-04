package main

import (
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
)

type claims struct {
	UserID string `json:"userID"`
	Email  string `json:"email"`
	jwt.RegisteredClaims
}

type registerRequest struct {
	Name     string `json:"name" binding:"required"`
	Email    string `json:"email" binding:"required,email"`
	Password string `json:"password" binding:"required"`
}

type loginRequest struct {
	Email    string `json:"email" binding:"required"`
	Password string `json:"password" binding:"required"`
}

func registerHandler(c *gin.Context) {
	var req registerRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		errorJSON(c, http.StatusBadRequest, "name, a valid email and password are required")
		return
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(req.Password), bcrypt.DefaultCost)
	if err != nil {
		errorJSON(c, http.StatusInternalServerError, "could not hash password")
		return
	}

	user := User{ID: uuid.NewString(), Name: req.Name, Email: strings.ToLower(req.Email), Password: string(hash)}
	err = db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(&user).Error; err != nil {
			return err
		}
		return tx.Create(&Wallet{UserID: user.ID}).Error
	})
	if errors.Is(err, gorm.ErrDuplicatedKey) {
		errorJSON(c, http.StatusConflict, "user with this email already exists")
		return
	}
	if err != nil {
		errorJSON(c, http.StatusInternalServerError, "could not register user")
		return
	}

	c.JSON(http.StatusCreated, gin.H{
		"userID":  user.ID,
		"name":    user.Name,
		"email":   user.Email,
		"message": "User registered successfully",
	})
}

func loginHandler(c *gin.Context) {
	var req loginRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		errorJSON(c, http.StatusUnauthorized, "Unauthorized")
		return
	}

	var user User
	err := db.First(&user, "email = ?", strings.ToLower(req.Email)).Error
	if err != nil || bcrypt.CompareHashAndPassword([]byte(user.Password), []byte(req.Password)) != nil {
		errorJSON(c, http.StatusUnauthorized, "Unauthorized")
		return
	}

	token, err := jwt.NewWithClaims(jwt.SigningMethodHS256, claims{
		UserID:           user.ID,
		Email:            user.Email,
		RegisteredClaims: jwt.RegisteredClaims{ExpiresAt: jwt.NewNumericDate(time.Now().Add(24 * time.Hour))},
	}).SignedString(secret)
	if err != nil {
		errorJSON(c, http.StatusInternalServerError, "could not create token")
		return
	}

	c.JSON(http.StatusOK, gin.H{"token": token})
}

func authMiddleware(c *gin.Context) {
	tokenString, found := strings.CutPrefix(c.GetHeader("Authorization"), "Bearer ")
	if !found || tokenString == "" {
		errorJSON(c, http.StatusUnauthorized, "Unauthorized")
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
		errorJSON(c, http.StatusUnauthorized, "Unauthorized")
		return
	}

	c.Set("userID", cl.UserID)
	c.Next()
}

func errorJSON(c *gin.Context, status int, msg string) {
	c.AbortWithStatusJSON(status, gin.H{"error": msg})
}

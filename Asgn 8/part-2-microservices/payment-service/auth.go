package main

import (
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"
)

type claims struct {
	UserID string `json:"userID"`
	Email  string `json:"email"`
	jwt.RegisteredClaims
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

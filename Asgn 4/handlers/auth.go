package handlers

import (
	"net/http"

	"auth/models"

	"github.com/gin-gonic/gin"
)

const ClaimsKey = "claims"

type loginRequest struct {
	Username string `json:"username" binding:"required"`
	Password string `json:"password" binding:"required"`
}

func Login(c *gin.Context) {
	var req loginRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "username and password are required"})
		return
	}

	user, ok := models.FindByUsername(req.Username)
	if !ok || !user.CheckPassword(req.Password) {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "Unauthorized"})
		return
	}

	token, err := newToken(user.ID, user.Name, user.Username)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "could not create token"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"accessToken": token})
}

func Me(c *gin.Context) {
	claims := c.MustGet(ClaimsKey).(*Claims)
	c.JSON(http.StatusOK, gin.H{
		"id":       claims.ID,
		"username": claims.Username,
		"name":     claims.Name,
	})
}

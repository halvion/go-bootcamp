package main

import (
	"errors"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"

	"instagram/shared"
)

var usernameRe = regexp.MustCompile(`^[a-z0-9_.]{3,30}$`)

type registerRequest struct {
	Username string `json:"username" binding:"required"`
	Email    string `json:"email" binding:"required,email"`
	Password string `json:"password" binding:"required,min=6"`
	Name     string `json:"name"`
}

type loginRequest struct {
	Username string `json:"username" binding:"required"`
	Password string `json:"password" binding:"required"`
}

type updateRequest struct {
	Name *string `json:"name"`
	Bio  *string `json:"bio" binding:"omitempty,max=150"`
}

type profile struct {
	User
	Followers int64 `json:"followers"`
	Following int64 `json:"following"`
}

func registerHandler(c *gin.Context) {
	var req registerRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		shared.Fail(c, http.StatusBadRequest, "username, a valid email and a password of at least 6 chars are required")
		return
	}
	req.Username = strings.ToLower(req.Username)
	if !usernameRe.MatchString(req.Username) {
		shared.Fail(c, http.StatusBadRequest, "username must be 3-30 chars of a-z, 0-9, _ or .")
		return
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(req.Password), bcrypt.DefaultCost)
	if err != nil {
		shared.Fail(c, http.StatusInternalServerError, "could not hash password")
		return
	}

	user := User{ID: uuid.NewString(), Username: req.Username, Email: strings.ToLower(req.Email), Password: string(hash), Name: req.Name}
	err = db.Create(&user).Error
	if errors.Is(err, gorm.ErrDuplicatedKey) {
		shared.Fail(c, http.StatusConflict, "username or email already taken")
		return
	}
	if err != nil {
		shared.Fail(c, http.StatusInternalServerError, "could not register")
		return
	}

	c.JSON(http.StatusCreated, user)
}

func loginHandler(c *gin.Context) {
	var req loginRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		shared.Fail(c, http.StatusUnauthorized, "unauthorized")
		return
	}

	var user User
	err := db.First(&user, "username = ?", strings.ToLower(req.Username)).Error
	if err != nil || bcrypt.CompareHashAndPassword([]byte(user.Password), []byte(req.Password)) != nil {
		shared.Fail(c, http.StatusUnauthorized, "unauthorized")
		return
	}

	token, err := shared.NewToken(user.ID, user.Username)
	if err != nil {
		shared.Fail(c, http.StatusInternalServerError, "could not create token")
		return
	}
	c.JSON(http.StatusOK, gin.H{"token": token, "user": user})
}

func loadProfile(c *gin.Context, id string) (profile, error) {
	var p profile
	if shared.GetJSON(c, cache, "profile:"+id, &p) {
		return p, nil
	}
	if err := db.First(&p.User, "id = ?", id).Error; err != nil {
		return p, err
	}
	db.Model(&Follow{}).Where("followee_id = ?", id).Count(&p.Followers)
	db.Model(&Follow{}).Where("follower_id = ?", id).Count(&p.Following)
	shared.SetJSON(c, cache, "profile:"+id, p, time.Minute)
	return p, nil
}

func sendProfile(c *gin.Context, id string) {
	p, err := loadProfile(c, id)
	if err != nil {
		shared.Fail(c, http.StatusNotFound, "user not found")
		return
	}
	c.JSON(http.StatusOK, p)
}

func meHandler(c *gin.Context) {
	sendProfile(c, c.GetString("userID"))
}

func profileHandler(c *gin.Context) {
	sendProfile(c, c.Param("id"))
}

func updateMeHandler(c *gin.Context) {
	var req updateRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		shared.Fail(c, http.StatusBadRequest, "bio must be at most 150 chars")
		return
	}
	id := c.GetString("userID")

	updates := map[string]any{}
	if req.Name != nil {
		updates["name"] = *req.Name
	}
	if req.Bio != nil {
		updates["bio"] = *req.Bio
	}
	if len(updates) > 0 {
		if err := db.Model(&User{}).Where("id = ?", id).Updates(updates).Error; err != nil {
			shared.Fail(c, http.StatusInternalServerError, "could not update profile")
			return
		}
		cache.Del(c, "profile:"+id)
	}
	sendProfile(c, id)
}

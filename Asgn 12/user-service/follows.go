package main

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"instagram/shared"
)

func followHandler(c *gin.Context) {
	me, target := c.GetString("userID"), c.Param("id")
	if me == target {
		shared.Fail(c, http.StatusBadRequest, "cannot follow yourself")
		return
	}
	if err := db.First(&User{}, "id = ?", target).Error; err != nil {
		shared.Fail(c, http.StatusNotFound, "user not found")
		return
	}

	err := db.Create(&Follow{FollowerID: me, FolloweeID: target}).Error
	if errors.Is(err, gorm.ErrDuplicatedKey) {
		shared.Fail(c, http.StatusConflict, "already following")
		return
	}
	if err != nil {
		shared.Fail(c, http.StatusInternalServerError, "could not follow")
		return
	}

	cache.Del(c, "profile:"+me, "profile:"+target)
	shared.Notify(log, shared.Notification{UserID: target, Type: "follow", ActorID: me, ActorName: c.GetString("username")})
	c.JSON(http.StatusCreated, gin.H{"message": "followed"})
}

func unfollowHandler(c *gin.Context) {
	me, target := c.GetString("userID"), c.Param("id")
	res := db.Delete(&Follow{}, "follower_id = ? AND followee_id = ?", me, target)
	if res.Error != nil {
		shared.Fail(c, http.StatusInternalServerError, "could not unfollow")
		return
	}
	if res.RowsAffected == 0 {
		shared.Fail(c, http.StatusNotFound, "not following")
		return
	}

	cache.Del(c, "profile:"+me, "profile:"+target)
	c.JSON(http.StatusOK, gin.H{"message": "unfollowed"})
}

func listUsers(c *gin.Context, match, pick string) {
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "50"))
	limit = min(max(limit, 1), 100)

	var users []User
	err := db.Where("id IN (?)", db.Model(&Follow{}).Select(pick).Where(match+" = ?", c.Param("id"))).
		Order("username").Limit(limit).Find(&users).Error
	if err != nil {
		shared.Fail(c, http.StatusInternalServerError, "could not load users")
		return
	}
	c.JSON(http.StatusOK, gin.H{"users": users})
}

func followersHandler(c *gin.Context) {
	listUsers(c, "followee_id", "follower_id")
}

func followingHandler(c *gin.Context) {
	listUsers(c, "follower_id", "followee_id")
}

func internalFollowingHandler(c *gin.Context) {
	ids := []string{}
	if err := db.Model(&Follow{}).Where("follower_id = ?", c.Param("id")).Pluck("followee_id", &ids).Error; err != nil {
		shared.Fail(c, http.StatusInternalServerError, "could not load following")
		return
	}
	c.JSON(http.StatusOK, gin.H{"ids": ids})
}

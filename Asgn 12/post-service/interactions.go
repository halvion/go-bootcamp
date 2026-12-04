package main

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"gorm.io/gorm"

	"instagram/shared"
)

type commentRequest struct {
	Text string `json:"text" binding:"required,max=500"`
}

func bump(tx *gorm.DB, postID, column string, delta int) error {
	return tx.Model(&Post{}).Where("id = ?", postID).Update(column, gorm.Expr(column+" + ?", delta)).Error
}

func likeHandler(c *gin.Context) {
	p, ok := findPost(c)
	if !ok {
		return
	}
	me := c.GetString("userID")

	err := db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(&Like{UserID: me, PostID: p.ID}).Error; err != nil {
			return err
		}
		return bump(tx, p.ID, "like_count", 1)
	})
	if errors.Is(err, gorm.ErrDuplicatedKey) {
		shared.Fail(c, http.StatusConflict, "already liked")
		return
	}
	if err != nil {
		shared.Fail(c, http.StatusInternalServerError, "could not like post")
		return
	}

	shared.Notify(log, shared.Notification{UserID: p.UserID, Type: "like", ActorID: me, ActorName: c.GetString("username"), PostID: p.ID})
	c.JSON(http.StatusCreated, gin.H{"likeCount": p.LikeCount + 1})
}

func unlikeHandler(c *gin.Context) {
	p, ok := findPost(c)
	if !ok {
		return
	}

	var removed bool
	err := db.Transaction(func(tx *gorm.DB) error {
		res := tx.Delete(&Like{}, "user_id = ? AND post_id = ?", c.GetString("userID"), p.ID)
		if res.Error != nil || res.RowsAffected == 0 {
			return res.Error
		}
		removed = true
		return bump(tx, p.ID, "like_count", -1)
	})
	if err != nil {
		shared.Fail(c, http.StatusInternalServerError, "could not unlike post")
		return
	}
	if !removed {
		shared.Fail(c, http.StatusNotFound, "not liked")
		return
	}
	c.JSON(http.StatusOK, gin.H{"likeCount": p.LikeCount - 1})
}

func commentHandler(c *gin.Context) {
	var req commentRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		shared.Fail(c, http.StatusBadRequest, "text is required (max 500 chars)")
		return
	}
	p, ok := findPost(c)
	if !ok {
		return
	}

	cm := Comment{ID: uuid.NewString(), PostID: p.ID, UserID: c.GetString("userID"), Username: c.GetString("username"), Text: req.Text}
	err := db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(&cm).Error; err != nil {
			return err
		}
		return bump(tx, p.ID, "comment_count", 1)
	})
	if err != nil {
		shared.Fail(c, http.StatusInternalServerError, "could not comment")
		return
	}

	shared.Notify(log, shared.Notification{UserID: p.UserID, Type: "comment", ActorID: cm.UserID, ActorName: cm.Username, PostID: p.ID})
	c.JSON(http.StatusCreated, cm)
}

func commentsHandler(c *gin.Context) {
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "50"))
	offset, _ := strconv.Atoi(c.DefaultQuery("offset", "0"))

	comments := []Comment{}
	err := db.Where("post_id = ?", c.Param("id")).Order("created_at").
		Limit(min(max(limit, 1), 100)).Offset(max(offset, 0)).Find(&comments).Error
	if err != nil {
		shared.Fail(c, http.StatusInternalServerError, "could not load comments")
		return
	}
	c.JSON(http.StatusOK, gin.H{"comments": comments})
}

package main

import (
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"go.uber.org/zap"
	"gorm.io/gorm"

	"instagram/shared"
)

type Notification struct {
	ID        string    `gorm:"type:varchar(36);primaryKey" json:"id"`
	UserID    string    `gorm:"type:varchar(36);not null;index" json:"-"`
	Type      string    `gorm:"type:varchar(20);not null" json:"type"`
	ActorID   string    `gorm:"type:varchar(36);not null" json:"actorID"`
	ActorName string    `json:"actorName"`
	PostID    string    `json:"postID,omitempty"`
	Read      bool      `gorm:"not null;default:false" json:"read"`
	CreatedAt time.Time `gorm:"index" json:"createdAt"`
}

var (
	db  *gorm.DB
	log *zap.Logger
	hub = newHub()
)

func main() {
	log = shared.NewLogger()
	defer log.Sync()
	db = shared.OpenDB("notifications", &Notification{})

	r := shared.NewRouter("notification-service", log)
	api := r.Group("/api/v1/notifications", shared.Auth)
	api.GET("", listHandler)
	api.POST("/read", readHandler)
	api.GET("/ws", wsHandler)

	r.POST("/internal/notifications", shared.Internal, createHandler)

	port := shared.Env("PORT", "8083")
	log.Info("notification-service listening", zap.String("port", port))
	if err := r.Run(":" + port); err != nil {
		log.Fatal("server stopped", zap.Error(err))
	}
}

func createHandler(c *gin.Context) {
	var in shared.Notification
	if err := c.ShouldBindJSON(&in); err != nil || in.UserID == "" || in.Type == "" {
		shared.Fail(c, http.StatusBadRequest, "userID and type are required")
		return
	}

	n := Notification{ID: uuid.NewString(), UserID: in.UserID, Type: in.Type, ActorID: in.ActorID, ActorName: in.ActorName, PostID: in.PostID}
	if err := db.Create(&n).Error; err != nil {
		shared.Fail(c, http.StatusInternalServerError, "could not save notification")
		return
	}

	delivered := hub.push(n.UserID, n)
	c.JSON(http.StatusCreated, gin.H{"id": n.ID, "delivered": delivered})
}

func listHandler(c *gin.Context) {
	q := db.Where("user_id = ?", c.GetString("userID"))
	if c.Query("unread") == "true" {
		q = q.Where("read = ?", false)
	}

	list := []Notification{}
	if err := q.Order("created_at DESC").Limit(50).Find(&list).Error; err != nil {
		shared.Fail(c, http.StatusInternalServerError, "could not load notifications")
		return
	}
	c.JSON(http.StatusOK, gin.H{"notifications": list})
}

func readHandler(c *gin.Context) {
	res := db.Model(&Notification{}).Where("user_id = ? AND read = ?", c.GetString("userID"), false).Update("read", true)
	if res.Error != nil {
		shared.Fail(c, http.StatusInternalServerError, "could not mark as read")
		return
	}
	c.JSON(http.StatusOK, gin.H{"updated": res.RowsAffected})
}

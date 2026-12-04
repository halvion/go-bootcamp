package main

import (
	"path/filepath"
	"time"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
	"gorm.io/gorm"

	"instagram/shared"
)

type Post struct {
	ID           string    `gorm:"type:varchar(36);primaryKey"`
	UserID       string    `gorm:"type:varchar(36);not null;index"`
	Username     string    `gorm:"not null"`
	Caption      string    `gorm:"type:text"`
	Image        string    `gorm:"not null"`
	Thumb        string    `gorm:"not null"`
	LikeCount    int       `gorm:"not null;default:0"`
	CommentCount int       `gorm:"not null;default:0"`
	CreatedAt    time.Time `gorm:"index"`
}

type PostTag struct {
	PostID string `gorm:"type:varchar(36);primaryKey"`
	Tag    string `gorm:"type:varchar(100);primaryKey;index"`
}

type Like struct {
	UserID    string `gorm:"type:varchar(36);primaryKey"`
	PostID    string `gorm:"type:varchar(36);primaryKey;index"`
	CreatedAt time.Time
}

type Comment struct {
	ID        string    `gorm:"type:varchar(36);primaryKey" json:"id"`
	PostID    string    `gorm:"type:varchar(36);not null;index" json:"postID"`
	UserID    string    `gorm:"type:varchar(36);not null" json:"userID"`
	Username  string    `gorm:"not null" json:"username"`
	Text      string    `gorm:"type:text;not null" json:"text"`
	CreatedAt time.Time `json:"createdAt"`
}

var (
	db       *gorm.DB
	cache    shared.Cache
	log      *zap.Logger
	imageDir string
	userURL  string
)

func main() {
	log = shared.NewLogger()
	defer log.Sync()
	db = shared.OpenDB("posts", &Post{}, &PostTag{}, &Like{}, &Comment{})
	cache = shared.NewCache()
	imageDir = filepath.Join(shared.Env("DATA_DIR", "data"), "images")
	userURL = shared.Env("USER_SERVICE_URL", "http://localhost:8081")

	r := shared.NewRouter("post-service", log)
	r.MaxMultipartMemory = 8 << 20
	r.Group("/images", func(c *gin.Context) {
		c.Header("Cache-Control", "public, max-age=31536000, immutable")
	}).Static("/", imageDir)

	api := r.Group("/api/v1", shared.Auth)
	api.POST("/posts", createPostHandler)
	api.GET("/posts", userPostsHandler)
	api.GET("/posts/:id", getPostHandler)
	api.DELETE("/posts/:id", deletePostHandler)
	api.POST("/posts/:id/like", likeHandler)
	api.DELETE("/posts/:id/like", unlikeHandler)
	api.POST("/posts/:id/comments", commentHandler)
	api.GET("/posts/:id/comments", commentsHandler)
	api.GET("/tags/:tag/posts", tagPostsHandler)
	api.GET("/feed", feedHandler)

	port := shared.Env("PORT", "8082")
	log.Info("post-service listening", zap.String("port", port))
	if err := r.Run(":" + port); err != nil {
		log.Fatal("server stopped", zap.Error(err))
	}
}

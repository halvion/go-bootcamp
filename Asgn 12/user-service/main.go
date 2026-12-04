package main

import (
	"time"

	"go.uber.org/zap"
	"gorm.io/gorm"

	"instagram/shared"
)

type User struct {
	ID        string    `gorm:"type:varchar(36);primaryKey" json:"id"`
	Username  string    `gorm:"uniqueIndex;not null" json:"username"`
	Email     string    `gorm:"uniqueIndex;not null" json:"-"`
	Password  string    `gorm:"not null" json:"-"`
	Name      string    `json:"name"`
	Bio       string    `json:"bio"`
	CreatedAt time.Time `json:"createdAt"`
}

type Follow struct {
	FollowerID string `gorm:"type:varchar(36);primaryKey"`
	FolloweeID string `gorm:"type:varchar(36);primaryKey;index"`
	CreatedAt  time.Time
}

var (
	db    *gorm.DB
	cache shared.Cache
	log   *zap.Logger
)

func main() {
	log = shared.NewLogger()
	defer log.Sync()
	db = shared.OpenDB("users", &User{}, &Follow{})
	cache = shared.NewCache()

	r := shared.NewRouter("user-service", log)
	api := r.Group("/api/v1/users")
	api.POST("/register", registerHandler)
	api.POST("/login", loginHandler)

	auth := api.Group("", shared.Auth)
	auth.GET("/me", meHandler)
	auth.PUT("/me", updateMeHandler)
	auth.GET("/:id", profileHandler)
	auth.POST("/:id/follow", followHandler)
	auth.DELETE("/:id/follow", unfollowHandler)
	auth.GET("/:id/followers", followersHandler)
	auth.GET("/:id/following", followingHandler)

	r.GET("/internal/users/:id/following", shared.Internal, internalFollowingHandler)

	port := shared.Env("PORT", "8081")
	log.Info("user-service listening", zap.String("port", port))
	if err := r.Run(":" + port); err != nil {
		log.Fatal("server stopped", zap.Error(err))
	}
}

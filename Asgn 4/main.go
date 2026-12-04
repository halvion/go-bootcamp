package main

import (
	"log"

	"auth/handlers"
	"auth/middleware"
	"auth/models"

	"github.com/gin-gonic/gin"
)

func main() {
	models.Seed()

	router := gin.Default()

	auth := router.Group("/api/auth")
	{
		auth.POST("/login", handlers.Login)
		auth.GET("/me", middleware.Auth(), handlers.Me)
	}

	if err := router.Run(":8080"); err != nil {
		log.Fatal(err)
	}
}

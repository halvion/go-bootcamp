package main

import (
	"errors"
	"log"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

const paymentTTL = 10 * time.Minute

type payRequest struct {
	MerchantID  string  `json:"merchantID" binding:"required"`
	Amount      float64 `json:"amount" binding:"required,min=1"`
	Description string  `json:"description"`
}

func expirePayments(q *gorm.DB) error {
	return q.Model(&Payment{}).
		Where("status = ? AND expires_at <= ?", "pending", time.Now()).
		Update("status", "expired").Error
}

func expirePaymentsJob() {
	for range time.Tick(30 * time.Second) {
		if err := expirePayments(db); err != nil {
			log.Printf("expire payments: %v", err)
		}
	}
}

func payHandler(c *gin.Context) {
	var req payRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		errorJSON(c, http.StatusBadRequest, "merchantID and an amount of at least 1 are required")
		return
	}
	userID := c.GetString("userID")

	balance, err := getBalance(userID)
	if err != nil {
		log.Printf("get balance: %v", err)
		errorJSON(c, http.StatusServiceUnavailable, "core service unavailable")
		return
	}
	if balance < req.Amount {
		errorJSON(c, http.StatusBadRequest, "insufficient funds")
		return
	}

	payment := Payment{
		ID:          uuid.NewString(),
		UserID:      userID,
		MerchantID:  req.MerchantID,
		Amount:      req.Amount,
		Description: req.Description,
		Status:      "pending",
		ExpiresAt:   time.Now().Add(paymentTTL),
	}
	if err := db.Create(&payment).Error; err != nil {
		errorJSON(c, http.StatusInternalServerError, "could not create payment")
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"transactionID": payment.ID,
		"status":        payment.Status,
		"expiresAt":     payment.ExpiresAt,
		"message":       "Payment created, confirm within 10 minutes",
		"newBalance":    balance,
	})
}

func confirmPaymentHandler(c *gin.Context) {
	userID := c.GetString("userID")
	id := c.Param("id")

	if err := expirePayments(db.Where("id = ?", id)); err != nil {
		errorJSON(c, http.StatusInternalServerError, "could not check payment")
		return
	}

	var payment Payment
	if err := db.First(&payment, "id = ? AND user_id = ?", id, userID).Error; err != nil {
		errorJSON(c, http.StatusNotFound, "payment not found")
		return
	}
	if payment.Status != "pending" {
		errorJSON(c, http.StatusBadRequest, "payment is "+payment.Status)
		return
	}

	newBalance, err := charge(payment)
	if errors.Is(err, errAlreadyCharged) {
		newBalance, err = getBalance(userID)
	}
	if errors.Is(err, errInsufficientFunds) {
		errorJSON(c, http.StatusBadRequest, "insufficient funds")
		return
	}
	if err != nil {
		log.Printf("charge: %v", err)
		errorJSON(c, http.StatusServiceUnavailable, "core service unavailable")
		return
	}

	if err := db.Model(&payment).Update("status", "completed").Error; err != nil {
		log.Printf("mark payment %s completed: %v", payment.ID, err)
	}

	c.JSON(http.StatusOK, gin.H{"transactionID": payment.ID, "message": "Payment successful", "newBalance": newBalance})
}

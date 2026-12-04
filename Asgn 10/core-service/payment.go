package main

import (
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	amqp "github.com/rabbitmq/amqp091-go"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const paymentTTL = 10 * time.Minute

type payRequest struct {
	MerchantID  string `json:"merchantID" binding:"required"`
	Amount      int    `json:"amount" binding:"required,min=1"`
	Description string `json:"description"`
}

func expirePaymentsJob() {
	for range time.Tick(30 * time.Second) {
		err := db.Model(&Transaction{}).
			Where("type = ? AND status = ? AND expires_at <= ?", "payment", "pending", time.Now()).
			Update("status", "expired").Error
		if err != nil {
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

	var wallet Wallet
	if err := db.First(&wallet, "user_id = ?", userID).Error; err != nil {
		errorJSON(c, http.StatusUnauthorized, "Unauthorized")
		return
	}
	if wallet.Balance < float64(req.Amount) {
		errorJSON(c, http.StatusBadRequest, "insufficient funds")
		return
	}

	now := time.Now()
	expiresAt := now.Add(paymentTTL)
	txn := Transaction{
		ID:          uuid.NewString(),
		UserID:      userID,
		Type:        "payment",
		Amount:      float64(req.Amount),
		FromAccount: userID,
		ToAccount:   req.MerchantID,
		Description: req.Description,
		Status:      "pending",
		CreatedAt:   now,
		ExpiresAt:   &expiresAt,
	}
	if err := db.Create(&txn).Error; err != nil {
		errorJSON(c, http.StatusInternalServerError, "could not create payment")
		return
	}

	msg := paymentMessage{PaymentID: txn.ID, UserID: userID, Amount: req.Amount, CreatedAt: now.UTC().Format(time.RFC3339)}
	if err := publish("payment", msg); err != nil {
		log.Printf("publish payment %s: %v", txn.ID, err)
		db.Model(&txn).Update("status", "failed")
		errorJSON(c, http.StatusServiceUnavailable, "payment queue unavailable")
		return
	}

	c.JSON(http.StatusAccepted, gin.H{
		"transactionID": txn.ID,
		"status":        "pending",
		"expiresAt":     expiresAt,
		"message":       "Payment is being processed",
	})
}

func paymentStatusHandler(c *gin.Context) {
	var txn Transaction
	err := db.First(&txn, "id = ? AND user_id = ? AND type = ?", c.Param("id"), c.GetString("userID"), "payment").Error
	if err != nil {
		errorJSON(c, http.StatusNotFound, "payment not found")
		return
	}

	c.JSON(http.StatusOK, gin.H{"transactionID": txn.ID, "amount": txn.Amount, "status": txn.Status})
}

func handleStatus(d amqp.Delivery) {
	var msg statusMessage
	if err := json.Unmarshal(d.Body, &msg); err != nil {
		log.Printf("bad status message: %v", err)
		d.Nack(false, false)
		return
	}

	status := msg.Status
	err := db.Transaction(func(tx *gorm.DB) error {
		var txn Transaction
		err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			First(&txn, "id = ? AND status = ? AND expires_at > ?", msg.PaymentID, "pending", time.Now()).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			status = "ignored"
			return nil
		}
		if err != nil {
			return err
		}

		if status == "completed" {
			_, err := addBalance(tx, txn.UserID, -txn.Amount)
			if errors.Is(err, errInsufficientFunds) {
				status = "failed"
			} else if err != nil {
				return err
			}
		}
		return tx.Model(&txn).Update("status", status).Error
	})
	if err != nil {
		log.Printf("update payment %s: %v", msg.PaymentID, err)
		d.Nack(false, !d.Redelivered)
		return
	}

	log.Printf("payment %s -> %s", msg.PaymentID, status)
	d.Ack(false)
}

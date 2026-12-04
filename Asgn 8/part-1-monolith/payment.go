package main

import (
	"errors"
	"log"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const paymentTTL = 10 * time.Minute

type payRequest struct {
	MerchantID  string  `json:"merchantID" binding:"required"`
	Amount      float64 `json:"amount" binding:"required,min=1"`
	Description string  `json:"description"`
}

func expirePayments(q *gorm.DB) error {
	return q.Model(&Transaction{}).
		Where("type = ? AND status = ? AND expires_at <= ?", "payment", "pending", time.Now()).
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

	var wallet Wallet
	if err := db.First(&wallet, "user_id = ?", userID).Error; err != nil {
		errorJSON(c, http.StatusUnauthorized, "Unauthorized")
		return
	}
	if wallet.Balance < req.Amount {
		errorJSON(c, http.StatusBadRequest, "insufficient funds")
		return
	}

	expiresAt := time.Now().Add(paymentTTL)
	txn := Transaction{
		ID:          uuid.NewString(),
		UserID:      userID,
		Type:        "payment",
		Amount:      req.Amount,
		FromAccount: userID,
		ToAccount:   req.MerchantID,
		Description: req.Description,
		Status:      "pending",
		ExpiresAt:   &expiresAt,
	}
	if err := db.Create(&txn).Error; err != nil {
		errorJSON(c, http.StatusInternalServerError, "could not create payment")
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"transactionID": txn.ID,
		"status":        txn.Status,
		"expiresAt":     expiresAt,
		"message":       "Payment created, confirm within 10 minutes",
		"newBalance":    wallet.Balance,
	})
}

func confirmPaymentHandler(c *gin.Context) {
	userID := c.GetString("userID")
	id := c.Param("id")

	if err := expirePayments(db.Where("id = ?", id)); err != nil {
		errorJSON(c, http.StatusInternalServerError, "could not check payment")
		return
	}

	var newBalance float64
	var notPending string // current status if the payment can no longer be confirmed
	err := db.Transaction(func(tx *gorm.DB) error {
		var txn Transaction
		err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			First(&txn, "id = ? AND user_id = ? AND type = ?", id, userID, "payment").Error
		if err != nil {
			return err
		}
		if txn.Status != "pending" {
			notPending = txn.Status
			return nil
		}

		if newBalance, err = addBalance(tx, userID, -txn.Amount); err != nil {
			return err
		}
		return tx.Model(&txn).Update("status", "completed").Error
	})

	switch {
	case errors.Is(err, gorm.ErrRecordNotFound):
		errorJSON(c, http.StatusNotFound, "payment not found")
	case errors.Is(err, errInsufficientFunds):
		errorJSON(c, http.StatusBadRequest, "insufficient funds")
	case err != nil:
		errorJSON(c, http.StatusInternalServerError, "could not confirm payment")
	case notPending != "":
		errorJSON(c, http.StatusBadRequest, "payment is "+notPending)
	default:
		c.JSON(http.StatusOK, gin.H{"transactionID": id, "message": "Payment successful", "newBalance": newBalance})
	}
}

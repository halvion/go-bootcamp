package main

import (
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

type chargeRequest struct {
	TransactionID string  `json:"transactionID" binding:"required"`
	UserID        string  `json:"userID" binding:"required"`
	MerchantID    string  `json:"merchantID" binding:"required"`
	Amount        float64 `json:"amount" binding:"required,min=1"`
	Description   string  `json:"description"`
}

func internalMiddleware(c *gin.Context) {
	if c.GetHeader("X-Internal-Key") != internalKey {
		errorJSON(c, http.StatusUnauthorized, "Unauthorized")
		return
	}
	c.Next()
}

func internalBalanceHandler(c *gin.Context) {
	var wallet Wallet
	if err := db.First(&wallet, "user_id = ?", c.Param("userID")).Error; err != nil {
		errorJSON(c, http.StatusNotFound, "wallet not found")
		return
	}

	c.JSON(http.StatusOK, gin.H{"userID": wallet.UserID, "balance": wallet.Balance})
}

func internalChargeHandler(c *gin.Context) {
	var req chargeRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		errorJSON(c, http.StatusBadRequest, "invalid charge request")
		return
	}

	txn := Transaction{
		ID:          req.TransactionID,
		UserID:      req.UserID,
		Type:        "payment",
		Amount:      req.Amount,
		FromAccount: req.UserID,
		ToAccount:   req.MerchantID,
		Description: req.Description,
		Status:      "completed",
	}
	var newBalance float64
	err := db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(&txn).Error; err != nil {
			return err
		}
		var err error
		newBalance, err = addBalance(tx, req.UserID, -req.Amount)
		return err
	})

	switch {
	case errors.Is(err, gorm.ErrDuplicatedKey):
		errorJSON(c, http.StatusConflict, "payment already charged")
	case errors.Is(err, errInsufficientFunds):
		errorJSON(c, http.StatusBadRequest, "insufficient funds")
	case err != nil:
		errorJSON(c, http.StatusInternalServerError, "could not charge wallet")
	default:
		c.JSON(http.StatusOK, gin.H{"newBalance": newBalance})
	}
}

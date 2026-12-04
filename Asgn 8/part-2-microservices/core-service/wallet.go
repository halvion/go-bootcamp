package main

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

var errInsufficientFunds = errors.New("insufficient funds")

type topUpRequest struct {
	Amount float64 `json:"amount" binding:"required,min=1"`
}

type transferRequest struct {
	ToUserID string  `json:"toUserID" binding:"required"`
	Amount   float64 `json:"amount" binding:"required,min=1"`
}

func addBalance(tx *gorm.DB, userID string, delta float64) (float64, error) {
	q := tx.Model(&Wallet{}).Where("user_id = ?", userID)
	if delta < 0 {
		q = q.Where("balance >= ?", -delta)
	}
	res := q.Update("balance", gorm.Expr("balance + ?", delta))
	if res.Error != nil {
		return 0, res.Error
	}
	if res.RowsAffected == 0 {
		return 0, errInsufficientFunds
	}

	var wallet Wallet
	if err := tx.First(&wallet, "user_id = ?", userID).Error; err != nil {
		return 0, err
	}
	return wallet.Balance, nil
}

func balanceHandler(c *gin.Context) {
	userID := c.GetString("userID")

	var wallet Wallet
	if err := db.First(&wallet, "user_id = ?", userID).Error; err != nil {
		errorJSON(c, http.StatusUnauthorized, "Unauthorized")
		return
	}

	c.JSON(http.StatusOK, gin.H{"userID": userID, "balance": wallet.Balance})
}

func topUpHandler(c *gin.Context) {
	var req topUpRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		errorJSON(c, http.StatusBadRequest, "amount must be at least 1")
		return
	}
	userID := c.GetString("userID")

	txn := Transaction{ID: uuid.NewString(), UserID: userID, Type: "topup", Amount: req.Amount, ToAccount: userID, Status: "completed"}
	var newBalance float64
	err := db.Transaction(func(tx *gorm.DB) error {
		var err error
		if newBalance, err = addBalance(tx, userID, req.Amount); err != nil {
			return err
		}
		return tx.Create(&txn).Error
	})
	if err != nil {
		errorJSON(c, http.StatusInternalServerError, "could not top up")
		return
	}

	c.JSON(http.StatusOK, gin.H{"transactionID": txn.ID, "message": "Top-up successful", "newBalance": newBalance})
}

func transferHandler(c *gin.Context) {
	var req transferRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		errorJSON(c, http.StatusBadRequest, "toUserID and an amount of at least 1 are required")
		return
	}
	userID := c.GetString("userID")

	if req.ToUserID == userID {
		errorJSON(c, http.StatusBadRequest, "cannot transfer to yourself")
		return
	}
	if err := db.First(&Wallet{}, "user_id = ?", req.ToUserID).Error; err != nil {
		errorJSON(c, http.StatusBadRequest, "recipient not found")
		return
	}

	out := Transaction{ID: uuid.NewString(), UserID: userID, Type: "transfer_out", Amount: req.Amount, FromAccount: userID, ToAccount: req.ToUserID, Status: "completed"}
	in := Transaction{ID: uuid.NewString(), UserID: req.ToUserID, Type: "transfer_in", Amount: req.Amount, FromAccount: userID, ToAccount: req.ToUserID, Status: "completed"}
	err := db.Transaction(func(tx *gorm.DB) error {
		if _, err := addBalance(tx, userID, -req.Amount); err != nil {
			return err
		}
		if _, err := addBalance(tx, req.ToUserID, req.Amount); err != nil {
			return err
		}
		return tx.Create(&[]Transaction{out, in}).Error
	})
	if errors.Is(err, errInsufficientFunds) {
		errorJSON(c, http.StatusBadRequest, "insufficient funds")
		return
	}
	if err != nil {
		errorJSON(c, http.StatusInternalServerError, "could not transfer")
		return
	}

	c.JSON(http.StatusAccepted, gin.H{"transactionID": out.ID, "status": "completed", "message": "Transfer completed successfully."})
}

func historyHandler(c *gin.Context) {
	userID := c.GetString("userID")
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "10"))
	page = max(page, 1)
	limit = min(max(limit, 1), 100)

	var total int64
	var txns []Transaction
	q := db.Model(&Transaction{}).Where("user_id = ?", userID)
	q.Count(&total)
	if err := q.Order("created_at DESC").Limit(limit).Offset((page - 1) * limit).Find(&txns).Error; err != nil {
		errorJSON(c, http.StatusInternalServerError, "could not load history")
		return
	}

	items := []gin.H{}
	for _, t := range txns {
		items = append(items, gin.H{
			"transactionID": t.ID,
			"type":          t.Type,
			"amount":        t.Amount,
			"from":          t.FromAccount,
			"to":            t.ToAccount,
			"timestamp":     t.CreatedAt,
			"status":        t.Status,
		})
	}

	c.JSON(http.StatusOK, gin.H{
		"transactions": items,
		"pagination": gin.H{
			"currentPage": page,
			"totalPages":  (int(total) + limit - 1) / limit,
			"totalItems":  total,
		},
	})
}

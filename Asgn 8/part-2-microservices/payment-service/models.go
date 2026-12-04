package main

import "time"

type Payment struct {
	ID          string  `gorm:"type:varchar(36);primaryKey"`
	UserID      string  `gorm:"type:varchar(36);not null;index"`
	MerchantID  string  `gorm:"not null"`
	Amount      float64 `gorm:"type:numeric(18,2);not null"`
	Description string
	Status      string `gorm:"type:varchar(20);not null;index"`
	CreatedAt   time.Time
	ExpiresAt   time.Time `gorm:"not null;index"`
}

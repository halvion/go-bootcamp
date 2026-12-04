package main

import "time"

type Payment struct {
	ID          string `gorm:"type:varchar(36);primaryKey"`
	UserID      string `gorm:"type:varchar(36);not null;index"`
	Amount      int    `gorm:"not null"`
	Status      string `gorm:"type:varchar(20);not null;index"`
	CreatedAt   time.Time
	ProcessedAt time.Time
}

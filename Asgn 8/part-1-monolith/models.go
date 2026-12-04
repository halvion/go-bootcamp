package main

import "time"

type User struct {
	ID       string `gorm:"type:varchar(36);primaryKey"`
	Name     string `gorm:"not null"`
	Email    string `gorm:"uniqueIndex;not null"`
	Password string `gorm:"not null"`
}

type Wallet struct {
	UserID  string  `gorm:"type:varchar(36);primaryKey"`
	User    User    `gorm:"constraint:OnDelete:CASCADE"`
	Balance float64 `gorm:"type:numeric(18,2);not null;default:0"`
}

type Transaction struct {
	ID          string  `gorm:"type:varchar(36);primaryKey"`
	UserID      string  `gorm:"type:varchar(36);not null;index"`
	Type        string  `gorm:"type:varchar(20);not null"`
	Amount      float64 `gorm:"type:numeric(18,2);not null"`
	FromAccount string
	ToAccount   string
	Description string
	Status      string    `gorm:"type:varchar(20);not null;index"`
	CreatedAt   time.Time `gorm:"index"`
	ExpiresAt   *time.Time
}

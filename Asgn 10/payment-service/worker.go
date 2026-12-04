package main

import (
	"encoding/json"
	"log"
	"time"

	amqp "github.com/rabbitmq/amqp091-go"
)

const (
	paymentTTL     = 10 * time.Minute
	processingTime = 2 * time.Second
)

func handlePayment(d amqp.Delivery) {
	var msg paymentMessage
	err := json.Unmarshal(d.Body, &msg)
	createdAt, timeErr := time.Parse(time.RFC3339, msg.CreatedAt)
	if err != nil || timeErr != nil || msg.PaymentID == "" || msg.Amount <= 0 {
		log.Printf("invalid payment message, sending to dlq: %s", d.Body)
		d.Nack(false, false)
		return
	}

	var payment Payment
	if db.First(&payment, "id = ?", msg.PaymentID).Error != nil {
		payment = Payment{ID: msg.PaymentID, UserID: msg.UserID, Amount: msg.Amount, Status: "completed", CreatedAt: createdAt}
		if time.Since(createdAt) > paymentTTL {
			payment.Status = "expired"
		} else {
			time.Sleep(processingTime)
		}
		payment.ProcessedAt = time.Now()

		if err := db.Create(&payment).Error; err != nil {
			fail(d, err)
			return
		}
	}

	if err := publish("status", statusMessage{PaymentID: payment.ID, Status: payment.Status}); err != nil {
		fail(d, err)
		return
	}

	log.Printf("payment %s %s (amount %d)", payment.ID, payment.Status, payment.Amount)
	d.Ack(false)
}

func fail(d amqp.Delivery, err error) {
	log.Printf("processing failed (redelivered=%v): %v", d.Redelivered, err)
	d.Nack(false, !d.Redelivered)
}

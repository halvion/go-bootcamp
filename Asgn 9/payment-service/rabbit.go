package main

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"sync"
	"time"

	amqp "github.com/rabbitmq/amqp091-go"
)

const (
	exchange     = "payment.exchange"
	dlx          = "payment.dlx"
	paymentQueue = "payment.queue"
	statusQueue  = "status.queue"
	deadQueue    = "payment.dlq"
)

type paymentMessage struct {
	PaymentID string `json:"payment_id"`
	UserID    string `json:"user_id"`
	Amount    int    `json:"amount"`
	CreatedAt string `json:"created_at"`
}

type statusMessage struct {
	PaymentID string `json:"payment_id"`
	Status    string `json:"status"`
}

var (
	conn  *amqp.Connection
	pubCh *amqp.Channel
	pubMu sync.Mutex
)

func connectRabbit(url string) {
	var err error
	for range 10 {
		if conn, err = amqp.Dial(url); err == nil {
			break
		}
		log.Printf("rabbitmq not ready: %v", err)
		time.Sleep(3 * time.Second)
	}
	if err != nil {
		log.Fatalf("failed to connect to rabbitmq: %v", err)
	}

	if pubCh, err = conn.Channel(); err != nil {
		log.Fatalf("failed to open channel: %v", err)
	}
	if err := declareTopology(pubCh); err != nil {
		log.Fatalf("failed to declare queues: %v", err)
	}
	if err := pubCh.Confirm(false); err != nil {
		log.Fatalf("failed to enable confirms: %v", err)
	}
}

func declareTopology(ch *amqp.Channel) error {
	for _, ex := range []string{exchange, dlx} {
		if err := ch.ExchangeDeclare(ex, "direct", true, false, false, false, nil); err != nil {
			return err
		}
	}

	queues := []struct {
		name, exchange, key string
		args                amqp.Table
	}{
		{paymentQueue, exchange, "payment", amqp.Table{"x-dead-letter-exchange": dlx, "x-dead-letter-routing-key": "payment"}},
		{statusQueue, exchange, "status", nil},
		{deadQueue, dlx, "payment", nil},
	}
	for _, q := range queues {
		if _, err := ch.QueueDeclare(q.name, true, false, false, false, q.args); err != nil {
			return err
		}
		if err := ch.QueueBind(q.name, q.key, q.exchange, false, nil); err != nil {
			return err
		}
	}
	return nil
}

func publish(key string, v any) error {
	body, err := json.Marshal(v)
	if err != nil {
		return err
	}

	pubMu.Lock()
	defer pubMu.Unlock()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	confirm, err := pubCh.PublishWithDeferredConfirmWithContext(ctx, exchange, key, false, false, amqp.Publishing{
		ContentType:  "application/json",
		DeliveryMode: amqp.Persistent,
		Body:         body,
	})
	if err != nil {
		return err
	}
	ok, err := confirm.WaitContext(ctx)
	if err != nil {
		return err
	}
	if !ok {
		return errors.New("broker rejected message")
	}
	return nil
}

func consume(queue string, handle func(amqp.Delivery)) {
	ch, err := conn.Channel()
	if err != nil {
		log.Fatalf("failed to open channel: %v", err)
	}
	if err := ch.Qos(1, 0, false); err != nil {
		log.Fatalf("failed to set qos: %v", err)
	}
	msgs, err := ch.Consume(queue, "", false, false, false, false, nil)
	if err != nil {
		log.Fatalf("failed to consume %s: %v", queue, err)
	}

	for d := range msgs {
		handle(d)
	}
	log.Fatalf("rabbitmq channel closed")
}

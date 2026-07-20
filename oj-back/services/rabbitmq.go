package services

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"sust-oj/back/database"
	"sync"
	"time"

	"github.com/google/uuid"
	amqp "github.com/rabbitmq/amqp091-go"
)

var (
	amqpConn *amqp.Connection
	amqpChan *amqp.Channel
	amqpMu   sync.RWMutex
)

type SubmissionMessage struct {
	ProblemID    string `json:"problem_id"`
	SubmissionID string `json:"submission_id"`
}

func InitRabbitMQ(url string) error {
	var conn *amqp.Connection
	var err error

	// Retry loop for RabbitMQ connection (can take a few seconds to start in Docker)
	for i := 0; i < 15; i++ {
		conn, err = amqp.Dial(url)
		if err == nil {
			break
		}
		slog.Warn("Failed to connect to RabbitMQ, retrying...", "error", err, "attempt", i+1)
		time.Sleep(2 * time.Second)
	}
	
	if err != nil {
		return fmt.Errorf("failed to connect to RabbitMQ after retries: %w", err)
	}

	ch, err := conn.Channel()
	if err != nil {
		conn.Close()
		return fmt.Errorf("failed to open a channel: %w", err)
	}

	// Declare the submissions queue
	_, err = ch.QueueDeclare(
		"submissions", // name
		true,          // durable
		false,         // delete when unused
		false,         // exclusive
		false,         // no-wait
		nil,           // arguments
	)
	if err != nil {
		ch.Close()
		conn.Close()
		return fmt.Errorf("failed to declare a queue: %w", err)
	}

	amqpMu.Lock()
	amqpConn = conn
	amqpChan = ch
	amqpMu.Unlock()

	return nil
}

func CloseRabbitMQ() {
	amqpMu.Lock()
	defer amqpMu.Unlock()

	if amqpChan != nil {
		amqpChan.Close()
	}
	if amqpConn != nil {
		amqpConn.Close()
	}
}

func PublishSubmission(problemID, submissionID uuid.UUID) error {
	amqpMu.RLock()
	ch := amqpChan
	amqpMu.RUnlock()

	if ch == nil {
		return fmt.Errorf("rabbitmq channel is not initialized")
	}

	msg := SubmissionMessage{
		ProblemID:    problemID.String(),
		SubmissionID: submissionID.String(),
	}

	body, err := json.Marshal(msg)
	if err != nil {
		return fmt.Errorf("failed to marshal submission message: %w", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	err = ch.PublishWithContext(ctx,
		"",            // exchange
		"submissions", // routing key
		false,         // mandatory
		false,         // immediate
		amqp.Publishing{
			ContentType:  "application/json",
			Body:         body,
			DeliveryMode: amqp.Persistent, // make message persistent
		})
	if err != nil {
		slog.Error("failed to publish submission message to rabbitmq", "error", err, "submissionID", submissionID)
		return err
	}

	slog.Info("successfully published submission to rabbitmq", "submissionID", submissionID, "problemID", problemID)
	return nil
}

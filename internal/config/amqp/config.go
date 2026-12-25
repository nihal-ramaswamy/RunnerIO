package amqpconfig

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/nihal-ramaswamy/RunnerIO/internal/constants"
	"github.com/nihal-ramaswamy/RunnerIO/internal/utils"
	amqp "github.com/rabbitmq/amqp091-go"
)

type AmqpConfig struct {
	Host string

	mu      sync.Mutex // guards conn and channel
	conn    *amqp.Connection
	channel *amqp.Channel
}

func NewAmqpConfig(host string) (*AmqpConfig, error) {
	config := &AmqpConfig{Host: host}
	if _, err := config.openChannel(); err != nil {
		return nil, err
	}
	return config, nil
}

func DefaultAmqpConfig() *AmqpConfig {
	config, err := NewAmqpConfig(utils.GetDotEnvVariable(constants.RABBITMQ_HOST))
	if err != nil {
		panic(fmt.Errorf("Failed to get amqp config: %s", err))
	}
	return config
}

// openChannel returns the current channel. If the connection was lost, it connects again first.
func (c *AmqpConfig) openChannel() (*amqp.Channel, error) {
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.channel != nil && !c.channel.IsClosed() {
		return c.channel, nil
	}
	if c.conn != nil {
		c.conn.Close()
	}

	conn, err := amqp.DialConfig(c.Host, amqp.Config{
		Heartbeat: 10 * time.Second,
		Locale:    "en_US",
		Dial:      amqp.DefaultDial(constants.PUBLISH_TIMEOUT),
	})
	if err != nil {
		return nil, fmt.Errorf("Failed to connect to RabbitMQ: %s", err)
	}
	channel, err := setUpChannel(conn)
	if err != nil {
		conn.Close()
		return nil, err
	}
	c.conn, c.channel = conn, channel
	return channel, nil
}

// setUpChannel declares the live lines queue once. Declaring it again while another
// goroutine publishes on the same channel makes RabbitMQ close the connection.
func setUpChannel(conn *amqp.Connection) (*amqp.Channel, error) {
	ch, err := conn.Channel()
	if err != nil {
		return nil, fmt.Errorf("Failed to open channel: %s", err)
	}

	err = ch.ExchangeDeclare(
		constants.EXCHANGE_NAME,
		amqp.ExchangeDirect,
		true,
		false,
		false,
		false,
		nil)
	if err != nil {
		return nil, fmt.Errorf("Failed to declare exchange: %s", err)
	}

	_, err = ch.QueueDeclare(
		constants.LIVE_LINES_QUEUE_NAME, // Name of the queue
		true,                            // Durable (persists across RabbitMQ restarts)
		false,                           // Delete when unused (automatically deleted when no consumers)
		false,                           // Exclusive (only one connection can use the queue)
		false,                           // No wait (false waits for the server to confirm the operation)
		nil,                             // Arguments (additional queue parameters)
	)
	if err != nil {
		return nil, fmt.Errorf("Failed to declare queue: %s", err)
	}

	err = ch.QueueBind(
		constants.LIVE_LINES_QUEUE_NAME, // queue name
		constants.LIVE_LINES_QUEUE_NAME, // routing key
		constants.EXCHANGE_NAME,         // exchange
		false,
		nil,
	)
	if err != nil {
		return nil, fmt.Errorf("Failed to bind queue: %s", err)
	}

	// RabbitMQ confirms every message that it has stored
	if err := ch.Confirm(false); err != nil {
		return nil, fmt.Errorf("Failed to turn on confirms: %s", err)
	}
	return ch, nil
}

// Publish puts a message on the live lines queue. It returns nil only once RabbitMQ has stored it.
func (c *AmqpConfig) Publish(data []byte) error {
	ctx, cancel := context.WithTimeout(context.Background(), constants.PUBLISH_TIMEOUT)
	defer cancel()

	channel, err := c.openChannel()
	if err != nil {
		return err
	}

	confirmation, err := channel.PublishWithDeferredConfirmWithContext(
		ctx,
		constants.EXCHANGE_NAME,         // Exchange name
		constants.LIVE_LINES_QUEUE_NAME, // Routing key
		false,                           // Mandatory
		false,                           // Immediate
		amqp.Publishing{
			ContentType:  "application/json",
			DeliveryMode: amqp.Persistent,
			Body:         data,
		},
	)
	if err != nil {
		return err
	}

	stored, err := confirmation.WaitContext(ctx)
	if err != nil {
		return err
	}
	if !stored {
		return errors.New("RabbitMQ did not store the message")
	}
	return nil
}

// Consume reads the live lines queue one message at a time, so points stay in order.
// Only one engine can read the queue, because the engine keeps the groups in memory.
func (c *AmqpConfig) Consume() (<-chan amqp.Delivery, error) {
	channel, err := c.openChannel()
	if err != nil {
		return nil, err
	}
	// Send 1 point at a time and wait for ACK before sending next
	if err := channel.Qos(1, 0, false); err != nil {
		return nil, err
	}
	return channel.Consume(
		constants.LIVE_LINES_QUEUE_NAME, // queue
		"",                              // consumer
		false,                           // auto-ack
		true,                            // exclusive
		false,                           // no-local
		false,                           // no-wait
		nil,                             // args
	)
}

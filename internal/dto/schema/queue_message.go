package dtoschema

import (
	"time"

	"go.mongodb.org/mongo-driver/bson/primitive"
)

// QueueMessage is what the service puts on the live lines queue, and what the engine saves.
type QueueMessage struct {
	// Set by the service, so a message that RabbitMQ delivers twice is saved once
	ID            primitive.ObjectID `json:"id" bson:"_id,omitempty"`
	LiveLinesData `bson:",inline"`
	ArrivedAt     time.Time `json:"arrived_at" bson:"arrived_at"`

	// Finish has no point. It comes after the last point of a game, and tells the engine to work out the result.
	Finish bool `json:"finish" bson:"-"`
}

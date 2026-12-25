package dtoschema

import (
	"encoding/json"
	"slices"
	"testing"
	"time"

	"github.com/nihal-ramaswamy/RunnerIO/internal/constants"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
)

func TestGroupStatusAndAccepts(t *testing.T) {
	waiting := RunnerGroupSchema{}
	started := RunnerGroupSchema{StartedAt: 1000, EndsAt: 2000}
	finished := RunnerGroupSchema{StartedAt: 1000, EndsAt: 2000, Finished: true}

	tests := []struct {
		name    string
		group   RunnerGroupSchema
		at      int64
		status  string
		accepts bool
	}{
		{"not started", waiting, 1500, constants.GAME_WAITING, false},
		{"at the start", started, 1000, constants.GAME_RUNNING, true},
		{"just before the end", started, 1999, constants.GAME_RUNNING, true},
		{"at the end", started, 2000, constants.GAME_FINISHING, false},
		{"finished", finished, 1500, constants.GAME_FINISHED, false},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			at := time.UnixMilli(test.at)
			if status := test.group.Status(at); status != test.status {
				t.Errorf("Expected status %v, got %v", test.status, status)
			}
			if accepts := test.group.Accepts(at); accepts != test.accepts {
				t.Errorf("Expected accepts %v, got %v", test.accepts, accepts)
			}
		})
	}
	if started.Accepts(time.UnixMilli(999)) {
		t.Errorf("Expected a point from before the start to be refused")
	}
}

func TestGameInfoWinners(t *testing.T) {
	tests := []struct {
		name     string
		finished bool
		ranking  []RunnerScore
		winners  []string
	}{
		{"one winner", true, []RunnerScore{{"a", 9}, {"b", 5}}, []string{"a"}},
		{"a tie", true, []RunnerScore{{"a", 9}, {"b", 9}, {"c", 1}}, []string{"a", "b"}},
		{"nobody won land", true, []RunnerScore{{"a", 0}, {"b", 0}}, []string{}},
		{"not finished", false, nil, []string{}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			group := RunnerGroupSchema{StartedAt: 1, EndsAt: 2, Finished: test.finished, Ranking: test.ranking}
			info := group.GameInfo(time.UnixMilli(5))
			if !slices.Equal(info.Winners, test.winners) {
				t.Errorf("Expected winners %v, got %v", test.winners, info.Winners)
			}
			if len(info.Ranking) != len(test.ranking) {
				t.Errorf("Expected ranking %v, got %v", test.ranking, info.Ranking)
			}
		})
	}
}

func TestValidatePoint(t *testing.T) {
	tests := []struct {
		name  string
		point RunnerLiveLinesSchemaRequest
		valid bool
	}{
		{"valid", RunnerLiveLinesSchemaRequest{12.9, 77.5, 1, "abc"}, true},
		{"no group code", RunnerLiveLinesSchemaRequest{12.9, 77.5, 1, ""}, false},
		{"no time", RunnerLiveLinesSchemaRequest{12.9, 77.5, 0, "abc"}, false},
		{"x and y the wrong way round", RunnerLiveLinesSchemaRequest{151.2, -33.8, 1, "abc"}, false},
		{"y out of range", RunnerLiveLinesSchemaRequest{12.9, 181, 1, "abc"}, false},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if err := test.point.Validate(); (err == nil) != test.valid {
				t.Errorf("Expected valid: %v, got %v", test.valid, err)
			}
		})
	}
}

// The service sends the message as JSON, and the engine saves it as BSON and reads it back as LiveLinesData
func TestQueueMessageRoundTrip(t *testing.T) {
	sent := QueueMessage{
		ID:            primitive.NewObjectID(),
		LiveLinesData: LiveLinesData{X: 1, Y: 2, Time: time.UnixMilli(3), Sender: "nihal", GroupCode: "abc"},
		ArrivedAt:     time.UnixMilli(4),
	}
	data, err := json.Marshal(sent)
	if err != nil {
		t.Fatal(err)
	}
	var received QueueMessage
	if err := json.Unmarshal(data, &received); err != nil {
		t.Fatal(err)
	}
	if received.ID != sent.ID || !received.ArrivedAt.Equal(sent.ArrivedAt) {
		t.Errorf("Expected %v, got %v", sent, received)
	}

	saved, err := bson.Marshal(received)
	if err != nil {
		t.Fatal(err)
	}
	var point LiveLinesData
	if err := bson.Unmarshal(saved, &point); err != nil {
		t.Fatal(err)
	}
	if point.X != 1 || point.Y != 2 || !point.Time.Equal(sent.Time) || point.Sender != "nihal" || point.GroupCode != "abc" {
		t.Errorf("Expected %v, got %v", sent.LiveLinesData, point)
	}
	if id := bson.Raw(saved).Lookup("_id").ObjectID(); id != sent.ID {
		t.Errorf("Expected the id %v to be saved, got %v", sent.ID, id)
	}
}

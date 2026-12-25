package dtoschema

import (
	"errors"
	"math"
	"time"
)

type RunnerLiveLinesSchemaRequest struct {
	X         float64 `json:"x"`
	Y         float64 `json:"y"`
	Time      int64   `json:"time"`
	GroupCode string  `json:"group_code"`
}

// Validate returns an error that the phone can show.
func (r *RunnerLiveLinesSchemaRequest) Validate() error {
	switch {
	case r.GroupCode == "":
		return errors.New("group_code is required")
	case r.Time <= 0:
		return errors.New("time is required, in milliseconds")
	case math.Abs(r.X) > 90:
		return errors.New("x is the latitude, between -90 and 90")
	case math.Abs(r.Y) > 180:
		return errors.New("y is the longitude, between -180 and 180")
	}
	return nil
}

func (r *RunnerLiveLinesSchemaRequest) ToRunnerLiveLinesSchema(sender string) *LiveLinesData {
	return &LiveLinesData{
		X:         r.X,
		Y:         r.Y,
		Time:      time.UnixMilli(r.Time),
		Sender:    sender,
		GroupCode: r.GroupCode,
	}
}

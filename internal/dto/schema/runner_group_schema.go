package dtoschema

import (
	"slices"
	"time"

	"github.com/nihal-ramaswamy/RunnerIO/internal/constants"
)

type RunnerGroupSchema struct {
	GroupName string   `json:"group_name"`
	GroupCode string   `json:"group_code"`
	CreatedAt int64    `json:"created_at"`
	Members   []string `json:"members"`
	Owner     string   `json:"owner"`

	// The game. Times are in milliseconds, and 0 until the owner starts it.
	StartedAt int64         `json:"started_at"`
	EndsAt    int64         `json:"ends_at"`
	Finished  bool          `json:"finished"` // true once the result below is final
	Ranking   []RunnerScore `json:"ranking"`
}

// RunnerScore is one line of the final result
type RunnerScore struct {
	Runner string  `json:"runner"`
	Area   float64 `json:"area"` // square metres
}

// GameInfo is what a phone sees of a game
type GameInfo struct {
	Status    string        `json:"status"`
	StartedAt int64         `json:"started_at"`
	EndsAt    int64         `json:"ends_at"`
	Ranking   []RunnerScore `json:"ranking"` // largest area first, empty until the game is finished
	Winners   []string      `json:"winners"` // more than one after a tie
}

// Member is someone in a group, with the name that the others see
type Member struct {
	ID   string `json:"id" bson:"_id"`
	Name string `json:"name" bson:"name"`
}

// GroupSummary is a group in the list of a user
type GroupSummary struct {
	GroupName   string   `json:"group_name"`
	GroupCode   string   `json:"group_code"`
	CreatedAt   int64    `json:"created_at"`
	Owner       string   `json:"owner"`
	MemberCount int      `json:"member_count"`
	Game        GameInfo `json:"game"`
}

// GroupDetails is a group with the names of its members
type GroupDetails struct {
	GroupSummary
	Members []Member `json:"members"`
}

func (g *RunnerGroupSchema) Summary(now time.Time) GroupSummary {
	return GroupSummary{
		GroupName:   g.GroupName,
		GroupCode:   g.GroupCode,
		CreatedAt:   g.CreatedAt,
		Owner:       g.Owner,
		MemberCount: len(g.Members),
		Game:        g.GameInfo(now),
	}
}

func (g *RunnerGroupSchema) IsMember(sub string) bool {
	return slices.Contains(g.Members, sub)
}

// Status returns where the game is at the given time.
func (g *RunnerGroupSchema) Status(now time.Time) string {
	switch {
	case g.StartedAt == 0:
		return constants.GAME_WAITING
	case g.Finished:
		return constants.GAME_FINISHED
	case now.UnixMilli() < g.EndsAt:
		return constants.GAME_RUNNING
	default:
		return constants.GAME_FINISHING
	}
}

// Accepts checks if a point that arrived at the given time counts.
func (g *RunnerGroupSchema) Accepts(arrived time.Time) bool {
	t := arrived.UnixMilli()
	return g.StartedAt != 0 && !g.Finished && t >= g.StartedAt && t < g.EndsAt
}

func (g *RunnerGroupSchema) GameInfo(now time.Time) GameInfo {
	info := GameInfo{
		Status:    g.Status(now),
		StartedAt: g.StartedAt,
		EndsAt:    g.EndsAt,
		Ranking:   []RunnerScore{},
		Winners:   []string{},
	}
	if !g.Finished {
		return info
	}
	info.Ranking = append(info.Ranking, g.Ranking...)
	for _, score := range g.Ranking {
		if score.Area > 0 && score.Area == g.Ranking[0].Area {
			info.Winners = append(info.Winners, score.Runner)
		}
	}
	return info
}

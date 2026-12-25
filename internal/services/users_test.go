package services

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/nihal-ramaswamy/RunnerIO/internal/constants"
	"github.com/nihal-ramaswamy/RunnerIO/internal/dto"
	dtoschema "github.com/nihal-ramaswamy/RunnerIO/internal/dto/schema"
)

func TestDefaultName(t *testing.T) {
	tests := map[string]string{
		"sam":                   "sam",
		" sam ":                 "sam",
		"sam@example.com":       "sam", // never show an email address
		"@example.com":          constants.DEFAULT_NAME,
		"":                      constants.DEFAULT_NAME,
		"a\nb":                  constants.DEFAULT_NAME,
		strings.Repeat("é", 40): strings.Repeat("é", constants.MAX_NAME_LENGTH),
	}
	for nickname, expected := range tests {
		if name := defaultName(&dto.UserData{Nickname: nickname}); name != expected {
			t.Errorf("Expected %q for %q, got %q", expected, nickname, name)
		}
	}
}

func TestWithoutUser(t *testing.T) {
	group := dtoschema.RunnerGroupSchema{
		Members: []string{"a", "b", "c"},
		Owner:   "a",
		Ranking: []dtoschema.RunnerScore{{Runner: "b", Area: 3}, {Runner: "a", Area: 2}, {Runner: "c", Area: 1}},
	}
	withoutUser(&group, "a")
	if !slices.Equal(group.Members, []string{"b", "c"}) || group.Owner != "b" {
		t.Errorf("Expected b to own the group with c, got %v and %v", group.Owner, group.Members)
	}
	if group.Ranking[1].Runner != constants.DELETED_USER || group.Ranking[1].Area != 2 || group.Ranking[0].Runner != "b" {
		t.Errorf("Expected the others to keep their place, got %v", group.Ranking)
	}

	withoutUser(&group, "c")
	withoutUser(&group, "b")
	if len(group.Members) != 0 || group.Owner != "" {
		t.Errorf("Expected an empty group, got %v and %v", group.Owner, group.Members)
	}
}

func TestRemoveRunner(t *testing.T) {
	m := groupMap{
		Polygons: []dtoschema.PolygonData{{Runner: "a"}, {Runner: "b"}, {Runner: "a"}},
		Used:     map[string][]usedSpan{"a": {}, "b": {}},
		Lost:     map[string]time.Time{"a": {}},
	}
	if m.removeRunner("c") {
		t.Errorf("Expected no change for someone who is not on the map")
	}
	if !m.removeRunner("a") || len(m.Polygons) != 1 || len(m.Used) != 1 || len(m.Lost) != 0 {
		t.Errorf("Expected only b to be left, got %v", m)
	}
}

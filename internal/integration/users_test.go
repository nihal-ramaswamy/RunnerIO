package integration

import (
	"context"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/nihal-ramaswamy/RunnerIO/internal/constants"
	dtoschema "github.com/nihal-ramaswamy/RunnerIO/internal/dto/schema"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
)

// newUser returns a user that no earlier test has used.
func newUser(name string) string {
	return fmt.Sprintf("auth0|%s%d", name, time.Now().UnixNano())
}

func collection(name string) *mongo.Collection {
	return mongoC.Database(constants.RUNNER_DATABASE).Collection(name)
}

// Issue 20: the phone app can show names, the members, and the groups of a user
func TestNamesAndGroups(t *testing.T) {
	g := newGame(t)
	sam := newUser("sam")
	calls := auth0.Calls("userinfo")
	if status := g.join(sam, nil); status != http.StatusOK {
		t.Fatalf("Failed to join: %v", status)
	}

	var me dtoschema.Member
	g.call(sam, http.MethodGet, "/runner/me", "", &me)
	if me.ID != sam || "auth0|"+me.Name != sam {
		t.Errorf("Expected the name from Auth0, got %v", me)
	}
	if calls = auth0.Calls("userinfo") - calls; calls != 1 {
		t.Errorf("Expected to ask Auth0 for the name once, got %v", calls)
	}

	for _, body := range []string{"", `{}`, `{"name":"  "}`, `{"name":"0123456789012345678901234567890"}`} {
		if status := g.call(sam, http.MethodPost, "/runner/me", body, nil); status != http.StatusBadRequest {
			t.Errorf("Expected 400 for %q, got %v", body, status)
		}
	}
	if status := g.call(sam, http.MethodPost, "/runner/me", `{"name":" Sam "}`, &me); status != http.StatusOK || me.Name != "Sam" {
		t.Errorf("Expected Sam, got %v and %v", status, me)
	}

	var details dtoschema.GroupDetails
	if status := g.call(sam, http.MethodGet, "/runner/group/"+g.code, "", &details); status != http.StatusOK {
		t.Errorf("Expected 200, got %v", status)
	}
	if details.GroupName != "test" || details.Owner != "owner" || details.MemberCount != 2 || details.Game.Status != constants.GAME_WAITING {
		t.Errorf("Expected the group, got %v", details)
	}
	if len(details.Members) != 2 || details.Members[1] != (dtoschema.Member{ID: sam, Name: "Sam"}) {
		t.Errorf("Expected the owner and Sam, got %v", details.Members)
	}
	if status := g.call("stranger", http.MethodGet, "/runner/group/"+g.code, "", nil); status != http.StatusForbidden {
		t.Errorf("Expected 403 for a stranger, got %v", status)
	}

	second := newGame(t, sam)
	var groups []dtoschema.GroupSummary
	g.call(sam, http.MethodGet, "/runner/groups", "", &groups)
	if len(groups) != 2 || groups[0].GroupCode != second.code || groups[1].GroupCode != g.code {
		t.Errorf("Expected both groups, newest first, got %v", groups)
	}
	g.call(newUser("nobody"), http.MethodGet, "/runner/groups", "", &groups)
	if groups == nil || len(groups) != 0 {
		t.Errorf("Expected an empty list, got %v", groups)
	}
}

// Issue 29: long group names and huge requests are refused
func TestGroupNameLimit(t *testing.T) {
	newGame(t)
	tests := []struct {
		name, body string
		expected   int
	}{
		{"30 letters", `{"group":"` + strings.Repeat("a", 30) + `"}`, http.StatusCreated},
		{"31 letters", `{"group":"` + strings.Repeat("a", 31) + `"}`, http.StatusBadRequest},
		{"30 accents", `{"group":"` + strings.Repeat("é", 30) + `"}`, http.StatusCreated},
		{"30 emoji", `{"group":"` + strings.Repeat("🏃", 30) + `"}`, http.StatusCreated},
		{"31 emoji", `{"group":"` + strings.Repeat("🏃", 31) + `"}`, http.StatusBadRequest},
		{"a huge request", `{"group":"` + strings.Repeat("a", 5_000_000) + `"}`, http.StatusBadRequest},
		{"a short name in a huge request", `{"group":"a","other":"` + strings.Repeat("a", 5_000_000) + `"}`, http.StatusBadRequest},
		{"not json", `group`, http.StatusBadRequest},
	}
	owner := newUser("sam")
	for _, test := range tests {
		var answer struct{ Code, Message string }
		status := (&game{t: t, url: server.URL}).call(owner, http.MethodPost, "/runner/createRunnerGroup", test.body, &answer)
		if status != test.expected || answer.Message == "" {
			t.Errorf("%v: expected %v and a message, got %v and %q", test.name, test.expected, status, answer.Message)
		}
		if answer.Code != "" {
			(&game{t: t, mongo: mongoC, redis: redisC, code: answer.Code}).delete()
		}
	}
}

// Joining works when Auth0 has had enough. The name comes later.
func TestNameWhenAuth0IsBusy(t *testing.T) {
	g := newGame(t, "auth0|busy")
	var details dtoschema.GroupDetails
	g.call("owner", http.MethodGet, "/runner/group/"+g.code, "", &details)
	if len(details.Members) != 2 || details.Members[1].Name != constants.DEFAULT_NAME {
		t.Errorf("Expected the default name, got %v", details.Members)
	}
}

// Issues 21 and 22: fake times and impossible jumps
func TestImpossiblePoints(t *testing.T) {
	g := newGame(t)
	g.play()
	ws, _ := g.dial("owner", "/ws/putOnQueueGroup/")
	if err := g.send(ws, 0, 0, g.clock-60_000); err != "the point is from before the game started" {
		t.Errorf("Expected the point to be refused, got %q", err)
	}
	if err := g.send(ws, 0, 0, time.Now().Add(time.Hour).UnixMilli()); err != "the point is in the future, please check the clock of the phone" {
		t.Errorf("Expected the point to be refused, got %q", err)
	}
	for i, corner := range [][2]float64{{0, 0}, {5000, 0}, {5000, 5000}, {0, 5000}, {0, 0}} {
		if err := g.send(ws, corner[0]*metre, corner[1]*metre, g.clock+int64(i)*5000); err != "" {
			t.Fatal(err)
		}
	}
	g.clock += 20_000
	g.square(ws, 0, 50)

	waitFor(t, "the real loop", 10*time.Second, func() bool {
		var areas map[string]float64
		g.call("owner", http.MethodGet, "/runner/area/"+g.code, "", &areas)
		if areas["owner"] > 2600 {
			t.Fatalf("Expected the fake loop to win nothing, got %v", areas)
		}
		return areas["owner"] > 2400
	})
	if saved := g.savedPoints(); saved != 7 {
		t.Errorf("Expected the 3 impossible points not to be saved, got %v points", saved)
	}
}

// Issue 24: a game that cannot be processed does not stop the others, and goes on once it is repaired
func TestBrokenGameDoesNotStopOthers(t *testing.T) {
	broken, healthy := newGame(t), newGame(t)
	broken.play()
	healthy.play()
	polygons := collection(constants.RUNNER_POLYGON_COLLECTION)
	ctx := context.Background()
	if _, err := polygons.InsertOne(ctx, bson.M{"_id": broken.code, "polygons": "not a list"}); err != nil {
		t.Fatal(err)
	}

	bad, _ := broken.dial("owner", "/ws/putOnQueueGroup/")
	good, _ := healthy.dial("owner", "/ws/putOnQueueGroup/")
	for range 5 {
		broken.run(bad, [2]float64{0, 0})
		healthy.run(good, [2]float64{0, 0})
	}
	waitFor(t, "the points of the healthy game", 15*time.Second, func() bool { return healthy.savedPoints() == 5 })

	if _, err := polygons.DeleteOne(ctx, bson.M{"_id": broken.code}); err != nil {
		t.Fatal(err)
	}
	broken.run(bad, [2]float64{0, 0})
	waitFor(t, "the repaired game", 10*time.Second, func() bool { return broken.savedPoints() == 1 })
}

func TestTooManyConnections(t *testing.T) {
	g := newGame(t)
	for i := range constants.MAX_CONNECTIONS + 1 {
		expected := http.StatusSwitchingProtocols
		if i == constants.MAX_CONNECTIONS {
			expected = http.StatusTooManyRequests
		}
		if _, status := g.dial("owner", "/ws/putOnQueueGroup/"); status != expected {
			t.Errorf("Expected %v for connection %v, got %v", expected, i+1, status)
		}
	}
}

// Issue 26: MongoDB must not read every group to find one
func TestIndexes(t *testing.T) {
	newGame(t)
	for name, fields := range map[string][]string{
		constants.RUNNER_GROUP_COLLECTION:      {"groupcode", "members", "endsat"},
		constants.RUNNER_LIVE_LINES_COLLECTION: {"group_code", "sender"},
	} {
		for _, field := range fields {
			waitFor(t, "the index on "+field, 5*time.Second, func() bool {
				indexes, err := collection(name).Indexes().ListSpecifications(context.Background())
				return err == nil && slices.ContainsFunc(indexes, func(i *mongo.IndexSpecification) bool { return i.Name == field+"_1" })
			})
		}
	}
}

// Issue 25: an account and everything about it is deleted from a waiting, a running and a finished game
func TestDeleteAccount(t *testing.T) {
	sam := newUser("sam")
	waiting, running, finished := newGame(t, sam), newGame(t, sam), newGame(t, sam)

	// Sam owns the waiting group, and is alone in another one
	waiting.set("owner", sam)
	waiting.set("members", []string{sam, "owner"})
	alone := newGame(t)
	alone.set("owner", sam)
	alone.set("members", []string{sam})

	for _, g := range []*game{running, finished} {
		g.play()
		ws, _ := g.dial(sam, "/ws/putOnQueueGroup/")
		owner, _ := g.dial("owner", "/ws/putOnQueueGroup/")
		g.square(ws, 0, 100)
		g.square(owner, 1000, 50)
	}
	finished.set("endsat", time.Now().UnixMilli())
	waitFor(t, "the result", 20*time.Second, func() bool { return finished.group().Finished })
	waitFor(t, "the points", 10*time.Second, func() bool { return running.savedPoints() == 10 })

	// Nothing is deleted if Auth0 refuses
	token := auth0.Token(sam, map[string]any{"iat": time.Now().Add(-time.Minute).Unix()})
	remove := func() int {
		request, err := http.NewRequest(http.MethodDelete, server.URL+"/runner/me", nil)
		if err != nil {
			t.Fatal(err)
		}
		request.Header.Set("Authorization", "Bearer "+token)
		response, err := http.DefaultClient.Do(request)
		if err != nil {
			t.Fatal(err)
		}
		response.Body.Close()
		return response.StatusCode
	}
	auth0.SetNoScope(true)
	if status := remove(); status != http.StatusInternalServerError {
		t.Errorf("Expected 500 without the permission, got %v", status)
	}
	auth0.SetNoScope(false)
	time.Sleep(2 * time.Second)
	if running.savedPoints() != 10 {
		t.Errorf("Expected nothing to be deleted")
	}

	if status := remove(); status != http.StatusOK {
		t.Fatalf("Expected 200, got %v", status)
	}
	if !slices.Contains(auth0.Deleted(), sam) {
		t.Errorf("Expected the login to be deleted, got %v", auth0.Deleted())
	}
	if status := remove(); status != http.StatusUnauthorized {
		t.Errorf("Expected the old token to be refused, got %v", status)
	}

	ctx := context.Background()
	waitFor(t, "the deletion", 10*time.Second, func() bool {
		count, err := collection(constants.RUNNER_USER_COLLECTION).CountDocuments(ctx, bson.M{"_id": sam})
		return err == nil && count == 0
	})
	// The id must be nowhere, whatever the fields are called
	names, err := mongoC.Database(constants.RUNNER_DATABASE).ListCollectionNames(ctx, bson.M{})
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range names {
		cursor, err := collection(name).Find(ctx, bson.M{})
		if err != nil {
			t.Fatal(err)
		}
		for cursor.Next(ctx) {
			if text := cursor.Current.String(); strings.Contains(text, sam) {
				t.Errorf("Expected nothing about the user in %v, got %v", name, text)
			}
		}
	}
	for _, g := range []*game{waiting, running, finished} {
		if cached := redisC.HGet(ctx, "live_map:"+g.code, "data").Val(); strings.Contains(cached, sam) {
			t.Errorf("Expected the user to be gone from the live map")
		}
		if group := g.group(); group.Owner != "owner" || !slices.Equal(group.Members, []string{"owner"}) {
			t.Errorf("Expected the owner to be left, got %v and %v", group.Owner, group.Members)
		}
	}
	if ranking := finished.group().Ranking; len(ranking) != 2 || ranking[0].Runner != constants.DELETED_USER || ranking[1].Runner != "owner" {
		t.Errorf("Expected the result to stay the same without the id, got %v", ranking)
	}
	if status := alone.call("owner", http.MethodGet, "/runner/group/"+alone.code, "", nil); status != http.StatusNotFound {
		t.Errorf("Expected the empty group to be deleted, got %v", status)
	}

	// The others play on
	owner, _ := running.dial("owner", "/ws/putOnQueueGroup/")
	running.run(owner, [2]float64{1000, 0})
	waitFor(t, "a new point", 10*time.Second, func() bool { return running.savedPoints() == 6 })
}

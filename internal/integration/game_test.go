// Package integration plays whole games with a real MongoDB, Redis and RabbitMQ.
//
// The tests are skipped unless these are set. Stop your own engine first, because only one can read the queue:
//
//	TEST_MONGO_URI=mongodb://admin:password@localhost:27017/
//	TEST_REDIS_ADDR=localhost:6379
//	TEST_RABBITMQ_URL=amqp://admin:admin@localhost/
//
// They make their own groups, and delete them again.
package integration

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/gorilla/websocket"
	"github.com/nihal-ramaswamy/RunnerIO/internal/api"
	amqpconfig "github.com/nihal-ramaswamy/RunnerIO/internal/config/amqp"
	wsconfig "github.com/nihal-ramaswamy/RunnerIO/internal/config/ws"
	"github.com/nihal-ramaswamy/RunnerIO/internal/constants"
	dtoschema "github.com/nihal-ramaswamy/RunnerIO/internal/dto/schema"
	"github.com/nihal-ramaswamy/RunnerIO/internal/fakeauth0"
	"github.com/nihal-ramaswamy/RunnerIO/internal/services"
	"github.com/redis/go-redis/v9"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
	"go.uber.org/zap"
)

const metre = 1 / 111195.0 // in degrees, close to the equator

type game struct {
	t     *testing.T
	url   string
	mongo *mongo.Client
	redis *redis.Client
	code  string
	clock int64 // the time of the last point, in milliseconds
	at    map[*websocket.Conn][2]float64
}

var (
	setUp  sync.Once
	server *httptest.Server
	mongoC *mongo.Client
	redisC *redis.Client
	auth0  *fakeauth0.Auth0
)

// newGame starts the service and the engine the first time, and makes a group owned by "owner".
func newGame(t *testing.T, members ...string) *game {
	t.Helper()
	uri, addr, host := os.Getenv("TEST_MONGO_URI"), os.Getenv("TEST_REDIS_ADDR"), os.Getenv("TEST_RABBITMQ_URL")
	if uri == "" || addr == "" || host == "" {
		t.Skip("TEST_MONGO_URI, TEST_REDIS_ADDR and TEST_RABBITMQ_URL are not set")
	}

	setUp.Do(func() {
		ctx := context.Background()
		auth0 = fakeauth0.New()
		for name, value := range auth0.Env() {
			os.Setenv(name, value)
		}

		var err error
		mongoC, err = mongo.Connect(ctx, options.Client().ApplyURI(uri))
		if err != nil {
			t.Fatal(err)
		}
		redisC = redis.NewClient(&redis.Options{Addr: addr, DB: 1}) // not the one that has the real tokens
		serviceQueue, err := amqpconfig.NewAmqpConfig(host)
		if err != nil {
			t.Fatal(err)
		}
		engineQueue, err := amqpconfig.NewAmqpConfig(host)
		if err != nil {
			t.Fatal(err)
		}

		gin.SetMode(gin.TestMode)
		router := gin.New()
		api.NewRoutes(router, zap.NewNop(), ctx, redisC, mongoC, serviceQueue, wsconfig.DefaultWsConfig())
		server = httptest.NewServer(router)
		go services.PersistAuditData(ctx, engineQueue, mongoC, redisC, zap.NewNop())
	})
	if server == nil {
		t.Fatal("The set up failed in an earlier test")
	}

	g := &game{t: t, url: server.URL, mongo: mongoC, redis: redisC, at: map[*websocket.Conn][2]float64{}}
	var created struct{ Code string }
	if status := g.call("owner", http.MethodPost, "/runner/createRunnerGroup", `{"group":"test"}`, &created); status != http.StatusCreated {
		t.Fatalf("Failed to create a group: %v", status)
	}
	g.code = created.Code
	t.Cleanup(g.delete)
	for _, member := range members {
		if status := g.join(member, nil); status != http.StatusOK {
			t.Fatalf("Failed to join: %v", status)
		}
	}
	return g
}

func (g *game) delete() {
	ctx := context.Background()
	db := g.mongo.Database(constants.RUNNER_DATABASE)
	db.Collection(constants.RUNNER_GROUP_COLLECTION).DeleteOne(ctx, bson.M{"groupcode": g.code})
	db.Collection(constants.RUNNER_LIVE_LINES_COLLECTION).DeleteMany(ctx, bson.M{"group_code": g.code})
	db.Collection(constants.RUNNER_POLYGON_COLLECTION).DeleteOne(ctx, bson.M{"_id": g.code})
	g.redis.Del(ctx, "live_map:"+g.code)
}

func (g *game) call(user, method, path, body string, answer any) int {
	g.t.Helper()
	request, err := http.NewRequest(method, g.url+path, bytes.NewBufferString(body))
	if err != nil {
		g.t.Fatal(err)
	}
	request.Header.Set("Authorization", "Bearer "+auth0.Token(user, nil))
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		g.t.Fatal(err)
	}
	defer response.Body.Close()
	if answer != nil {
		if err := json.NewDecoder(response.Body).Decode(answer); err != nil {
			g.t.Fatal(err)
		}
	}
	return response.StatusCode
}

func (g *game) join(user string, answer any) int {
	g.t.Helper()
	return g.call(user, http.MethodGet, "/runner/joinRunnerGroup/"+g.code, "", answer)
}

func (g *game) start(user string) int {
	g.t.Helper()
	return g.call(user, http.MethodPost, "/runner/startGame/"+g.code, `{"minutes":30}`, nil)
}

// play starts the game 25 minutes ago, so there is time for points in it.
func (g *game) play() {
	g.t.Helper()
	if status := g.start("owner"); status != http.StatusOK {
		g.t.Fatalf("Failed to start the game: %v", status)
	}
	g.clock = time.Now().Add(-25 * time.Minute).UnixMilli()
	g.set("startedat", g.clock)
}

func (g *game) set(field string, value any) {
	g.t.Helper()
	_, err := g.mongo.Database(constants.RUNNER_DATABASE).Collection(constants.RUNNER_GROUP_COLLECTION).
		UpdateOne(context.Background(), bson.M{"groupcode": g.code}, bson.M{"$set": bson.M{field: value}})
	if err != nil {
		g.t.Fatal(err)
	}
}

func (g *game) group() dtoschema.RunnerGroupSchema {
	g.t.Helper()
	group, err := services.GetGroup(context.Background(), g.mongo, g.code)
	if err != nil {
		g.t.Fatal(err)
	}
	return group
}

func (g *game) savedPoints() int {
	g.t.Helper()
	count, err := g.mongo.Database(constants.RUNNER_DATABASE).Collection(constants.RUNNER_LIVE_LINES_COLLECTION).
		CountDocuments(context.Background(), bson.M{"group_code": g.code})
	if err != nil {
		g.t.Fatal(err)
	}
	return int(count)
}

func (g *game) dial(user, path string) (*websocket.Conn, int) {
	g.t.Helper()
	header := http.Header{"Authorization": {"Bearer " + auth0.Token(user, nil)}}
	ws, response, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(g.url, "http")+path, header)
	if err != nil {
		if response == nil {
			g.t.Fatal(err)
		}
		return nil, response.StatusCode
	}
	g.t.Cleanup(func() { ws.Close() })
	return ws, response.StatusCode
}

// send puts one point on the queue and returns the error that the phone gets.
func (g *game) send(ws *websocket.Conn, x, y float64, at int64) string {
	message := fmt.Sprintf(`{"x":%v,"y":%v,"time":%v,"group_code":"%v"}`, x, y, at, g.code)
	return g.sendText(ws, message)
}

func (g *game) sendText(ws *websocket.Conn, message string) string {
	if err := ws.WriteMessage(websocket.TextMessage, []byte(message)); err != nil {
		return err.Error()
	}
	var answer struct{ Message, Error string }
	ws.SetReadDeadline(time.Now().Add(15 * time.Second))
	if err := ws.ReadJSON(&answer); err != nil {
		return err.Error()
	}
	return answer.Error
}

// run sends points in metres from (0, 0), at 10 metres a second, and at least 10 seconds apart.
func (g *game) run(ws *websocket.Conn, points ...[2]float64) {
	g.t.Helper()
	for _, p := range points {
		last, ok := g.at[ws]
		if !ok {
			last = p
		}
		g.at[ws] = p
		g.clock += int64(max(10, math.Hypot(p[0]-last[0], p[1]-last[1])/10) * 1000)
		if err := g.send(ws, p[0]*metre, p[1]*metre, g.clock); err != "" {
			g.t.Fatal(err)
		}
	}
}

// square runs a square of the given size, with its corner x metres from (0, 0).
func (g *game) square(ws *websocket.Conn, x, size float64) {
	g.t.Helper()
	g.run(ws, [2]float64{x, 0}, [2]float64{x + size, 0}, [2]float64{x + size, size}, [2]float64{x, size}, [2]float64{x, 0})
}

func readMap(t *testing.T, ws *websocket.Conn, timeout time.Duration) dtoschema.RunnerResponse {
	t.Helper()
	var response dtoschema.RunnerResponse
	ws.SetReadDeadline(time.Now().Add(timeout))
	if err := ws.ReadJSON(&response); err != nil {
		t.Fatalf("Failed to read the live map: %s", err)
	}
	return response
}

func waitFor(t *testing.T, what string, timeout time.Duration, done func() bool) {
	t.Helper()
	for deadline := time.Now().Add(timeout); time.Now().Before(deadline); time.Sleep(250 * time.Millisecond) {
		if done() {
			return
		}
	}
	t.Fatalf("Timed out waiting for %s", what)
}

// Issue 16: everyone who is told that they joined must be saved, and nobody more than the maximum
func TestJoinAtTheSameMoment(t *testing.T) {
	g := newGame(t)
	var wg sync.WaitGroup
	var mu sync.Mutex
	joined := []string{"owner"}
	for i := range 30 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			user := fmt.Sprintf("runner%d", i)
			var answer struct{ Message string }
			g.join(user, &answer)
			if answer.Message == "Joined group successfully" {
				mu.Lock()
				joined = append(joined, user)
				mu.Unlock()
			}
		}()
	}
	wg.Wait()

	members := g.group().Members
	if len(members) != constants.MAX_GROUP_MEMBERS {
		t.Errorf("Expected %v members, got %v", constants.MAX_GROUP_MEMBERS, len(members))
	}
	slices.Sort(members)
	slices.Sort(joined)
	if !slices.Equal(members, joined) {
		t.Errorf("Expected the members to be %v, got %v", joined, members)
	}
}

// Issue 5: only the owner starts the game, once, and nobody joins after that
func TestStartGame(t *testing.T) {
	g := newGame(t, "runner")
	for _, body := range []string{"", `{"minutes":0}`, `{"minutes":-5}`, `{"minutes":1441}`} {
		if status := g.call("owner", http.MethodPost, "/runner/startGame/"+g.code, body, nil); status != http.StatusBadRequest {
			t.Errorf("Expected 400 for %q, got %v", body, status)
		}
	}
	if status := g.start("runner"); status != http.StatusForbidden {
		t.Errorf("Expected 403 for someone who is not the owner, got %v", status)
	}
	if status := g.start("owner"); status != http.StatusOK {
		t.Errorf("Expected 200, got %v", status)
	}
	group := g.group()
	if length := group.EndsAt - group.StartedAt; length != 30*60*1000 {
		t.Errorf("Expected 30 minutes, got %v ms", length)
	}
	if status := g.start("owner"); status != http.StatusConflict {
		t.Errorf("Expected 409 the second time, got %v", status)
	}
	if status := g.join("late", nil); status != http.StatusConflict {
		t.Errorf("Expected 409 for joining late, got %v", status)
	}
	if status := g.call("owner", http.MethodPost, "/runner/startGame/nothing", `{"minutes":30}`, nil); status != http.StatusNotFound {
		t.Errorf("Expected 404 for a group that does not exist, got %v", status)
	}
}

// Issue 14: strangers cannot watch a group, read its scores or add points to it
func TestStrangersAreRefused(t *testing.T) {
	g := newGame(t)
	g.start("owner")
	for _, path := range []string{"/runner/area/", "/runner/results/"} {
		if status := g.call("stranger", http.MethodGet, path+g.code, "", nil); status != http.StatusForbidden {
			t.Errorf("Expected 403 for %v, got %v", path, status)
		}
	}
	if _, status := g.dial("stranger", "/ws/eatProcessorQueue/"+g.code); status != http.StatusForbidden {
		t.Errorf("Expected 403 for the live map, got %v", status)
	}
	ws, _ := g.dial("stranger", "/ws/putOnQueueGroup/")
	if err := g.send(ws, 1, 1, 1); err != "you are not a member of this group" {
		t.Errorf("Expected the point to be refused, got %q", err)
	}
}

// Issues 12 and 13: every point that a phone is told is saved must be saved,
// with 8 runners sending at the same moment while others come and go
func TestNoPointIsLost(t *testing.T) {
	runners := []string{"r0", "r1", "r2", "r3", "r4", "r5", "r6", "r7"}
	g := newGame(t, runners...)
	g.play()

	stop := make(chan struct{})
	var watchers sync.WaitGroup
	watchers.Add(1)
	go func() {
		defer watchers.Done()
		for {
			select {
			case <-stop:
				return
			default:
				header := http.Header{"Authorization": {"Bearer " + auth0.Token("owner", nil)}}
				ws, _, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(g.url, "http")+"/ws/eatProcessorQueue/"+g.code, header)
				if err != nil {
					t.Errorf("Failed to reconnect: %s", err)
					return
				}
				ws.ReadMessage()
				ws.Close()
				time.Sleep(250 * time.Millisecond) // a user can only make a few requests a second
			}
		}
	}()

	const points = 50
	var wg sync.WaitGroup
	for i, runner := range runners {
		ws, _ := g.dial(runner, "/ws/putOnQueueGroup/")
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := range points {
				if err := g.send(ws, float64(i), float64(j)*metre, g.clock+int64(j+1)*1000); err != "" {
					t.Errorf("Failed to send a point: %s", err)
				}
			}
		}()
	}
	wg.Wait()
	close(stop)
	watchers.Wait()

	waitFor(t, "all points", 30*time.Second, func() bool { return g.savedPoints() == points*len(runners) })
}

// Issue 18: a bad message gets an error, saves nothing and does not stop the messages after it
func TestBadMessage(t *testing.T) {
	g := newGame(t)
	ws, _ := g.dial("owner", "/ws/putOnQueueGroup/")
	if err := g.send(ws, 0, 0, 1000); err != "the game has not started" {
		t.Errorf("Expected the point to be refused, got %q", err)
	}
	g.play()
	if err := g.send(ws, 0, 0, g.clock+1000); err != "" {
		t.Errorf("Expected the point to be saved, got %q", err)
	}
	if err := g.sendText(ws, "not json"); err != "incorrect message format" {
		t.Errorf("Expected an error, got %q", err)
	}
	if err := g.sendText(ws, fmt.Sprintf(`{"x":1,"y":1,"group_code":"%v"}`, g.code)); err == "" {
		t.Errorf("Expected an error for a point without a time")
	}

	// A phone that reconnects while the old connection is still open gets answers on both
	again, _ := g.dial("owner", "/ws/putOnQueueGroup/")
	if err := g.send(again, 0, 0, g.clock+2000); err != "" {
		t.Errorf("Expected an answer on the new connection, got %q", err)
	}
	ws.Close()
	if err := g.send(again, 0, 0, g.clock+3000); err != "" {
		t.Errorf("Expected an answer after the old connection closed, got %q", err)
	}
	waitFor(t, "3 points", 10*time.Second, func() bool { return g.savedPoints() == 3 })
	time.Sleep(500 * time.Millisecond)
	if saved := g.savedPoints(); saved != 3 {
		t.Errorf("Expected 3 points, got %v", saved)
	}
}

// Issues 5, 9, 15 and 17: a whole game with several watchers, from the start to the winner
func TestWholeGame(t *testing.T) {
	g := newGame(t, "small", "crossed")
	watchers := []*websocket.Conn{}
	for _, user := range []string{"owner", "small", "crossed", "owner"} {
		ws, _ := g.dial(user, "/ws/eatProcessorQueue/"+g.code)
		watchers = append(watchers, ws)
		if status := readMap(t, ws, 5*time.Second).Game.Status; status != constants.GAME_WAITING {
			t.Errorf("Expected the map at once with status waiting, got %v", status)
		}
	}

	g.play()
	for _, ws := range watchers {
		if status := readMap(t, ws, 5*time.Second).Game.Status; status != constants.GAME_RUNNING {
			t.Errorf("Expected status running, got %v", status)
		}
	}

	owner, _ := g.dial("owner", "/ws/putOnQueueGroup/")
	small, _ := g.dial("small", "/ws/putOnQueueGroup/")
	crossed, _ := g.dial("crossed", "/ws/putOnQueueGroup/")
	g.run(crossed, [2]float64{50, -30}, [2]float64{50, 30}) // the owner's square goes over this trail
	g.square(owner, 0, 100)
	g.square(small, 300, 50)

	// Everyone gets the new map from the cache
	for _, ws := range watchers {
		response := readMap(t, ws, constants.LIVE_MAP_REFRESH+5*time.Second)
		for len(response.Polygons) < 2 {
			response = readMap(t, ws, constants.LIVE_MAP_REFRESH+5*time.Second)
		}
		for _, point := range response.LiveLines {
			if point.Sender == "crossed" {
				t.Errorf("Expected the crossed trail to be gone")
			}
		}
	}
	// Someone who connects now gets it without waiting for a refresh
	late, _ := g.dial("small", "/ws/eatProcessorQueue/"+g.code)
	if polygons := readMap(t, late, 2*time.Second).Polygons; len(polygons) != 2 {
		t.Errorf("Expected 2 polygons at once, got %v", len(polygons))
	}

	var areas map[string]float64
	if status := g.call("small", http.MethodGet, "/runner/area/"+g.code, "", &areas); status != http.StatusOK {
		t.Errorf("Expected 200, got %v", status)
	}
	if areas["owner"] < 9900 || areas["owner"] > 10100 || areas["small"] < 2475 || areas["small"] > 2525 {
		t.Errorf("Expected about 10000 and 2500 square metres, got %v", areas)
	}

	// End the game now. The last loop is won just before the end and must count
	g.square(small, 600, 200)
	g.set("endsat", time.Now().UnixMilli())
	again, _ := g.dial("owner", "/ws/putOnQueueGroup/")
	if err := g.send(again, 0, 0, g.clock); err != "the game is over" {
		t.Errorf("Expected the point to be refused, got %q", err)
	}

	var result dtoschema.GameInfo
	waitFor(t, "the result", constants.FINISH_DELAY+10*time.Second, func() bool {
		g.call("crossed", http.MethodGet, "/runner/results/"+g.code, "", &result)
		return result.Status == constants.GAME_FINISHED
	})
	if !slices.Equal(result.Winners, []string{"small"}) {
		t.Errorf("Expected small to win, got %v", result.Winners)
	}
	if len(result.Ranking) != 3 || result.Ranking[1].Runner != "owner" || result.Ranking[2].Area != 0 {
		t.Errorf("Expected small, owner, crossed, got %v", result.Ranking)
	}

	for _, ws := range watchers {
		response := readMap(t, ws, 15*time.Second)
		for response.Game.Status != constants.GAME_FINISHED {
			response = readMap(t, ws, 15*time.Second)
		}
		if !slices.Equal(response.Game.Winners, []string{"small"}) {
			t.Errorf("Expected the winner on the live map, got %v", response.Game.Winners)
		}
	}
}

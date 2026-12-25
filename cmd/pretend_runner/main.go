// Pretend runner plays a short game on your running setup and checks the result. Run it with:
//
//	TOKEN="$TOKEN" go run ./cmd/pretend_runner
//
// It makes a new group for the user of the token, runs once around a square in it, and waits for the result.
// It takes a bit more than a minute. The token is only sent to the server, and never printed.
package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/gorilla/websocket"
	dtoschema "github.com/nihal-ramaswamy/RunnerIO/internal/dto/schema"
)

const (
	host = "localhost:8080"

	side  = 40.0 // metres
	speed = 4.0  // metres a second

	// The corner where the run starts, in Hyde Park in London
	startX = 51.5080
	startY = -0.1650

	metresPerDegree = 111195.0
)

type runner struct {
	token string
	id    string
	code  string
}

func main() {
	r := &runner{token: strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(os.Getenv("TOKEN")), "Bearer "))}
	if err := r.play(); err != nil {
		fmt.Printf("FAIL  %s\n\nThe pretend run stopped here.\n", err)
		os.Exit(1)
	}
	fmt.Println("\nEverything passed.")
}

func pass(format string, values ...any) {
	fmt.Printf("PASS  "+format+"\n", values...)
}

func (r *runner) play() error {
	if r.token == "" {
		return errors.New(`there is no token. Set TOKEN in this Terminal, and run: TOKEN="$TOKEN" go run ./cmd/pretend_runner`)
	}

	if err := r.call(http.MethodGet, "/healthcheck/healthcheck", "", nil); err != nil {
		return fmt.Errorf("the server does not answer: %w", err)
	}
	pass("the server is up")

	var me dtoschema.Member
	if err := r.call(http.MethodGet, "/runner/me", "", &me); err != nil {
		return fmt.Errorf("could not log in: %w", err)
	}
	r.id = me.ID
	pass("logged in as %q", me.Name)

	var group struct{ Code string }
	if err := r.call(http.MethodPost, "/runner/createRunnerGroup", `{"group":"Pretend run"}`, &group); err != nil {
		return fmt.Errorf("could not make a group: %w", err)
	}
	r.code = group.Code
	pass("made the group %s", r.code)

	// Connect before the start, because the game is only a minute
	points, err := r.connect("/ws/putOnQueueGroup/")
	if err != nil {
		return fmt.Errorf("could not connect to send points: %w", err)
	}
	defer points.Close()
	liveMap, err := r.connect("/ws/eatProcessorQueue/" + r.code)
	if err != nil {
		return fmt.Errorf("could not connect to the live map: %w", err)
	}
	defer liveMap.Close()
	pass("connected both websockets")

	var game dtoschema.GameInfo
	if err := r.call(http.MethodPost, "/runner/startGame/"+r.code, `{"minutes":1}`, &game); err != nil {
		return fmt.Errorf("could not start the game: %w", err)
	}
	pass("started a game of 1 minute")

	onMap := make(chan error, 1)
	var mapArea float64
	go func() {
		var err error
		mapArea, err = r.watch(liveMap)
		onMap <- err
	}()

	if err := r.run(points); err != nil {
		return err
	}

	area, err := r.waitForArea()
	if err != nil {
		return err
	}
	if err := checkArea(area); err != nil {
		return err
	}
	pass("won %.0f square metres, about right for a square of %.0f", area, side*side)

	if err := <-onMap; err != nil {
		return fmt.Errorf("the live map does not show the land: %w", err)
	}
	if err := checkArea(mapArea); err != nil {
		return fmt.Errorf("on the live map, %w", err)
	}
	pass("the live map shows the land")

	return r.waitForResult()
}

// run goes once around the square, with one point a second.
func (r *runner) run(ws *websocket.Conn) error {
	seconds := int(4 * side / speed)
	fmt.Printf("      running %.0f m, which takes %d seconds\n", 4*side, seconds)
	next := time.NewTicker(time.Second)
	defer next.Stop()
	for i := 0; i <= seconds; i++ {
		x, y := position(float64(i) * speed)
		point := map[string]any{"x": x, "y": y, "time": time.Now().UnixMilli(), "group_code": r.code}
		var answer struct{ Message, Error string }
		ws.SetWriteDeadline(time.Now().Add(10 * time.Second))
		if err := ws.WriteJSON(point); err != nil {
			return fmt.Errorf("could not send point %d: %w", i+1, err)
		}
		ws.SetReadDeadline(time.Now().Add(15 * time.Second))
		if err := ws.ReadJSON(&answer); err != nil {
			return fmt.Errorf("no answer to point %d: %w", i+1, err)
		}
		if answer.Error != "" {
			return fmt.Errorf("the server refused point %d: %s%s", i+1, answer.Error, clockHint(answer.Error))
		}
		if i > 0 && i%10 == 0 {
			fmt.Printf("      %d of %d seconds\n", i, seconds)
		}
		if i < seconds {
			<-next.C
		}
	}
	pass("the server confirmed all %d points", seconds+1)
	return nil
}

func clockHint(message string) string {
	if strings.Contains(message, "future") || strings.Contains(message, "before the game") {
		return ". The clock in Docker is probably wrong, restarting Docker Desktop fixes that"
	}
	return ""
}

// position returns where someone is on the square after a number of metres. x is the latitude, y the longitude.
func position(metres float64) (x, y float64) {
	corner := int(metres / side)
	along := metres - float64(corner)*side
	corners := [][4]float64{{0, 0, 1, 0}, {side, 0, 0, 1}, {side, side, -1, 0}, {0, side, 0, -1}}
	c := corners[corner%4]
	north, east := c[0]+c[2]*along, c[1]+c[3]*along
	return startX + north/metresPerDegree, startY + east/(metresPerDegree*math.Cos(startX*math.Pi/180))
}

// checkArea allows for a loop that closes a few metres before the start.
func checkArea(area float64) error {
	if area < side*side*0.85 || area > side*side*1.1 {
		return fmt.Errorf("won %.0f square metres instead of about %.0f", area, side*side)
	}
	return nil
}

func (r *runner) waitForArea() (float64, error) {
	for range 10 {
		areas := map[string]float64{}
		if err := r.call(http.MethodGet, "/runner/area/"+r.code, "", &areas); err != nil {
			return 0, fmt.Errorf("could not get the area: %w", err)
		}
		if areas[r.id] > 0 {
			return areas[r.id], nil
		}
		time.Sleep(time.Second)
	}
	return 0, errors.New("the points arrived but won no land. The engine has to process them, so check: docker logs --tail 50 go_runner_engine")
}

// watch reads the live map until it has land of the runner, and returns its area in square metres.
func (r *runner) watch(ws *websocket.Conn) (float64, error) {
	ws.SetReadDeadline(time.Now().Add(80 * time.Second))
	for {
		var response dtoschema.RunnerResponse
		if err := ws.ReadJSON(&response); err != nil {
			return 0, err
		}
		area := 0.0
		for _, polygon := range response.Polygons {
			if polygon.Runner == r.id {
				area += areaOf(polygon.Coords)
			}
		}
		if area > 0 {
			return area, nil
		}
	}
}

// areaOf returns the square metres inside a line, for land that has no holes.
func areaOf(line []dtoschema.CoordinateStruct) float64 {
	area := 0.0
	for i, a := range line {
		b := line[(i+1)%len(line)]
		// From the first point, because the differences are tiny next to the numbers themselves
		area += (a.X-line[0].X)*(b.Y-line[0].Y) - (b.X-line[0].X)*(a.Y-line[0].Y)
	}
	return math.Abs(area/2) * metresPerDegree * metresPerDegree * math.Cos(startX*math.Pi/180)
}

func (r *runner) waitForResult() error {
	fmt.Println("      waiting for the game to end")
	var result dtoschema.GameInfo
	for range 60 {
		if err := r.call(http.MethodGet, "/runner/results/"+r.code, "", &result); err != nil {
			return fmt.Errorf("could not get the result: %w", err)
		}
		if result.Status == "finished" {
			if !slices.Equal(result.Winners, []string{r.id}) {
				return fmt.Errorf("the game finished, but the winners are %v", result.Winners)
			}
			pass("the game finished, and you are the winner")
			return nil
		}
		time.Sleep(time.Second)
	}
	return fmt.Errorf("the game is still %q. The engine has to finish it, so check: docker logs --tail 50 go_runner_engine", result.Status)
}

func (r *runner) header() http.Header {
	return http.Header{"Authorization": {"Bearer " + r.token}}
}

func (r *runner) call(method, path, body string, answer any) error {
	request, err := http.NewRequest(method, "http://"+host+path, strings.NewReader(body))
	if err != nil {
		return err
	}
	request.Header = r.header()
	client := http.Client{Timeout: 20 * time.Second}
	response, err := client.Do(request)
	if err != nil {
		return fmt.Errorf("%w. Is Docker up? Check: docker compose ps", err)
	}
	defer response.Body.Close()
	if err := checkStatus(response); err != nil {
		return err
	}
	if answer == nil {
		return nil
	}
	return json.NewDecoder(response.Body).Decode(answer)
}

func (r *runner) connect(path string) (*websocket.Conn, error) {
	ws, response, err := websocket.DefaultDialer.Dial("ws://"+host+path, r.header())
	if err != nil && response != nil {
		if statusErr := checkStatus(response); statusErr != nil {
			return nil, statusErr
		}
	}
	return ws, err
}

// checkStatus explains the answers that are not a success.
func checkStatus(response *http.Response) error {
	if response.StatusCode < 400 {
		return nil
	}
	hint := ""
	switch response.StatusCode {
	case http.StatusUnauthorized:
		hint = ". The token has expired or has the wrong audience, so get a new one. The reason is in: docker logs --tail 50 go_runner_service"
	case http.StatusNotFound:
		hint = ". The containers may still have the old code, so run: docker compose up --build -d"
	case http.StatusInternalServerError, http.StatusServiceUnavailable:
		hint = ". The reason is in: docker logs --tail 50 go_runner_service"
	}
	body, _ := io.ReadAll(io.LimitReader(response.Body, 500))
	return fmt.Errorf("status %d %s%s", response.StatusCode, strings.TrimSpace(string(body)), hint)
}

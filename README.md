# RunnerIO
Running + PaperIO

## Getting Started

### Prerequisties
- Go 1.18+
- Docker

### Running it
1. Copy `.env.example` to `.env` and fill in the Auth0 values and your own passwords.
2. Run `docker compose up --build`.

To run the two apps outside Docker, start only the databases with `docker compose up mongodb runner_redis amqp`, then run `make run_service` and `make run_engine`.

Run one engine only. It keeps the games being played in memory, and a second one waits until the first one stops.

### Playing a game
Every request needs an `Authorization: Bearer <token>` header. The phone must ask Auth0 for the token with the `audience` from `AUTH0_AUDIENCE`, because the server cannot check other tokens. A 401 means that the user has to log in again, a 429 means that the phone sends too many requests, and a 503 means that it should try again.

| Step | Request |
|---|---|
| My id and name | `GET /runner/me` |
| Change my name | `POST /runner/me` with `{"name": "Sam"}`, at most 30 characters |
| My groups, newest first | `GET /runner/groups` |
| Delete my account | `DELETE /runner/me` |
| Make a group | `POST /runner/createRunnerGroup` with `{"group": "name"}`, at most 30 characters |
| Join it | `GET /runner/joinRunnerGroup/:groupcode`, at most 16 members |
| Start the timer (owner only) | `POST /runner/startGame/:groupcode` with `{"minutes": 30}`, at most 120 |
| Send points | websocket `/ws/putOnQueueGroup/` |
| See the live map | websocket `/ws/eatProcessorQueue/:groupcode` |
| Area of each runner | `GET /runner/area/:groupcode` |
| Group, its owner and the names of its members | `GET /runner/group/:groupcode` |
| Status, ranking and winners | `GET /runner/results/:groupcode` |

A point is `{"x": latitude, "y": longitude, "time": milliseconds, "group_code": "..."}`. Each one gets one answer: `{"message": ...}` if it is saved, or `{"error": ...}` if it is not.

These points are ignored:
- From more than 10 seconds before the start of the game, or more than 10 seconds in the future. The phone gets an error.
- Too far from the last one, which means faster than 12 metres a second. It is nearly always a wrong GPS reading, so the phone gets no error. If the points stay in the new place for 30 seconds, the runner starts a new line there.

A phone that sends more than 5 points a second for a long time gets its answers later. It can send 100 saved points at once after it was offline.

The live map comes from a cache that is updated every 10 seconds. A phone gets the cached map when it connects, and again when it changes. `holes` in a polygon are not part of the land.

The status goes from `waiting` to `running`, `finishing` and `finished`. The ranking is final when it is `finished`, a few seconds after the timer ends.

Crossing someone's unfinished trail wipes that trail. This does not count while two runners are side by side, which means at most 50 m apart both now and 30 seconds ago.

A phone that was offline must send its saved points oldest first. They only cross trails that were already there when they were run, and the runner keeps them, even if someone crossed that path in the meantime.

### Deleting an account
`DELETE /runner/me` deletes the login in Auth0, and then the name, points and land of the user. It cannot be undone. In old results the user becomes `deleted-user`. Their groups go to the member who joined first after them, and groups without members are deleted.

### Tests
`make test` runs the tests. The ones in `internal/integration` play whole games, and are skipped unless you set the variables at the top of `game_test.go`.

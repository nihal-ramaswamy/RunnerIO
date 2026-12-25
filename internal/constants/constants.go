package constants

import "time"

const (
	// Environment variables
	POSTGRES_HOST     = "POSTGRES_HOST"
	POSTGRES_PORT     = "POSTGRES_PORT"
	POSTGRES_USER     = "POSTGRES_USER"
	POSTGRES_PASSWORD = "POSTGRES_PASSWORD"
	POSTGRES_NAME     = "POSTGRES_NAME"

	REDIS_PASSWORD = "REDIS_PASSWORD"
	REDIS_HOST     = "REDIS_HOST"
	REDIS_PORT     = "REDIS_PORT"

	SERVER_SERVICE_PORT = "SERVER_SERVICE_PORT"
	SERVER_ENGINE_PORT  = "SERVER_ENGINE_PORT"
	SERVER_HOST         = "SERVER_HOST"

	SECRET_KEY = "SECRET_KEY"

	ENV = "ENV"

	MONGO_HOST                      = "MONGO_HOST"
	MONGO_INITDB_ROOT_USERNAME      = "MONGO_INITDB_ROOT_USERNAME"
	MONGO_INITDB_ROOT_PASSWORD      = "MONGO_INITDB_ROOT_PASSWORD"
	ME_CONFIG_MONGODB_SERVER        = "ME_CONFIG_MONGODB_SERVER"
	ME_CONFIG_MONGODB_PORT          = "ME_CONFIG_MONGODB_PORT"
	ME_CONFIG_MONGODB_ADMINUSERNAME = "ME_CONFIG_MONGODB_ADMINUSERNAME"
	ME_CONFIG_MONGODB_ADMINPASSWORD = "ME_CONFIG_MONGODB_ADMINPASSWORD"
	ME_CONFIG_BASICAUTH_USERNAME    = "ME_CONFIG_BASICAUTH_USERNAME"
	ME_CONFIG_BASICAUTH_PASSWORD    = "ME_CONFIG_BASICAUTH_PASSWORD"

	CLIENT_ORIGIN_URL = "CLIENT_ORIGIN_URL"
	AUTH0_AUDIENCE    = "AUTH0_AUDIENCE"
	AUTH0_AUTHORITY   = "AUTH0_AUTHORITY"

	MGMT_AUTH0_CLIENT_ID     = "MGMT_AUTH0_CLIENT_ID"
	MGMT_AUTH0_CLIENT_SECRET = "MGMT_AUTH0_CLIENT_SECRET"
	MGMT_AUTH0_AUDIENCE      = "MGMT_AUTH0_AUDIENCE"

	RABBITMQ_HOST = "RABBITMQ_HOST"

	// Helpers
	MGMT_ACCESS_TOKEN     = "mgmtAccessToken"
	TOKEN_EXPIRY_TIME     = 23 * time.Hour
	EXCHANGE_NAME         = "runner"
	LIVE_LINES_QUEUE_NAME = "live_lines"

	MAX_GROUP_MEMBERS = 16

	// How long the service waits for RabbitMQ to store a point
	PUBLISH_TIMEOUT = 5 * time.Second
	// The engine works out the result this long after the timer ends, so the last points are in the queue by then
	FINISH_DELAY = PUBLISH_TIMEOUT + time.Second
	// How often the engine updates the cached map that phones see
	LIVE_MAP_REFRESH = 10 * time.Second
	// How long an unused map stays in Redis, or an unused group in the memory of the engine
	LIVE_MAP_EXPIRY   = 24 * time.Hour
	IDLE_GROUP_EXPIRY = 30 * time.Minute

	MAX_GAME_MINUTES = 2 * 60

	// How far a phone's clock may be off
	CLOCK_TOLERANCE = 10 * time.Second

	// Limits for one user. Points above the limit wait, other requests get a 429
	POINTS_PER_SECOND   = 5
	POINTS_BURST        = 100 // for a phone that was offline for a while
	REQUESTS_PER_SECOND = 5
	REQUESTS_BURST      = 30
	MAX_CONNECTIONS     = 10 // of each kind of websocket
	MAX_BODY_BYTES      = 4096

	// A websocket that does not answer a ping in this time is closed
	PING_INTERVAL = 30 * time.Second
	PONG_TIMEOUT  = 75 * time.Second

	MAX_NAME_LENGTH = 30 // of a user or a group, in characters
	MAX_USER_GROUPS = 50 // the newest ones are shown

	// Tokens from before an account was deleted are refused for this long. Auth0 tokens last at most 30 days
	DELETED_USER_EXPIRY = 30 * 24 * time.Hour

	SERVER      = "SERVER"
	SERVER_PORT = "SERVER_PORT"
	SERVICE     = "service"
	ENGINE      = "engine"
)

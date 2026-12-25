package constants

const (
	DELTA = 1e-5

	// At least one point of a loop must be this far from its last point. Otherwise the runner was standing still
	MIN_LOOP_DISTANCE_METERS = 20

	// The size of the squares that are used to find where a line comes back to itself
	GRID_SQUARE_METERS = 25

	// Two runners are side by side if they are this close now, and were this close TOGETHER_SECONDS ago
	TOGETHER_METERS  = 50
	TOGETHER_SECONDS = 30
	// How far back the engine remembers where everyone was, for points that arrive late from a phone that was offline
	RECENT_MINUTES = 15

	// A point that is further from the last one than this allows is ignored. 12 metres per second is about the
	// fastest anyone has ever run
	MAX_METERS_PER_SECOND = 12
	// GPS can put a runner who stands still a little further away
	JUMP_TOLERANCE_METERS = 2
	// If the points stay in the new place for this long, the runner really is there, and starts a new line
	NEW_PLACE_SECONDS = 30

	// The longest unfinished line, about 5 hours of running. The oldest points of a longer one are dropped
	MAX_LINE_POINTS = 20000

	// Takes the place of someone who deleted their account in old results
	DELETED_USER = "deleted-user"
	DEFAULT_NAME = "Runner"
)

// Where a game is
const (
	GAME_WAITING   = "waiting"   // the owner has not started it
	GAME_RUNNING   = "running"   // points count
	GAME_FINISHING = "finishing" // the timer has ended, the last points are being worked out
	GAME_FINISHED  = "finished"  // the ranking is final
)

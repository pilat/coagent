package sessionwire

import "time"

// Schedule is the session's stored schedule as exposed to its tools.
type Schedule struct {
	ID           int64
	CronExpr     string
	OneShotAt    *time.Time
	InputMessage string
	LastFiredAt  *time.Time
	Fresh        bool
}

// CreatedSchedule identifies a new schedule and its next occurrence.
type CreatedSchedule struct {
	ID       int64
	NextFire time.Time
}

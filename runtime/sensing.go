package runtime

import (
	"strings"
	"time"
)

func (thread *Thread) TouchingColor(color Value) bool {
	return thread.World.TouchingColor != nil && thread.World.TouchingColor(thread.Self, Value{}, color, false)
}

func (thread *Thread) ColorTouchingColor(mask, color Value) bool {
	return thread.World.TouchingColor != nil && thread.World.TouchingColor(thread.Self, mask, color, true)
}

func (thread *Thread) Loudness() float64 {
	if thread.World.Loudness == nil {
		return -1
	}
	return thread.World.Loudness()
}

func (thread *Thread) Current(menu string) float64 {
	now := time.Now()
	switch strings.ToLower(menu) {
	case "year":
		return float64(now.Year())
	case "month":
		return float64(now.Month())
	case "date":
		return float64(now.Day())
	case "dayofweek", "day of week":
		return float64(now.Weekday() + 1)
	case "hour":
		return float64(now.Hour())
	case "minute":
		return float64(now.Minute())
	case "second":
		return float64(now.Second())
	default:
		return 0
	}
}

func (thread *Thread) DaysSince2000() float64 {
	now := time.Now()
	localClock := time.Date(now.Year(), now.Month(), now.Day(), now.Hour(), now.Minute(), now.Second(), now.Nanosecond(), time.UTC)
	epoch := time.Date(2000, time.January, 1, 0, 0, 0, 0, time.UTC)
	return localClock.Sub(epoch).Hours() / 24
}

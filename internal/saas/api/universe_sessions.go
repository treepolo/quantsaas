package api

import (
	feed "quantsaas/internal/saas/universefeed"
	"time"
)

// A historical backfill models publication time, not the later download time.
// A same-session snapshot cannot be available before the actual observation.
var taipei, _ = time.LoadLocation("Asia/Taipei")
var eastern, _ = time.LoadLocation("America/New_York")

func sessionTimes(q feed.Quote) (int64, int64, error) {
	zone, opens, released := taipei, 9*time.Hour, 20*time.Hour
	if q.Market == "US" {
		zone, opens, released = eastern, 9*time.Hour+30*time.Minute, 16*time.Hour+15*time.Minute
		if q.Source == "massive" {
			released = 20*time.Hour + 15*time.Minute
		}
	}
	day, e := time.ParseInLocation(time.DateOnly, q.Date, zone)
	if e != nil {
		return 0, 0, e
	}
	known := day.Add(released).UnixMilli()
	if q.AvailableMS < day.AddDate(0, 0, 1).UnixMilli() {
		known = max(known, q.AvailableMS)
	}
	return day.Add(opens).UnixMilli(), known, nil
}

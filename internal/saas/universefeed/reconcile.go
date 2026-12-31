package universefeed

import (
	"context"
	"errors"
	"math"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

const ActionRevision = 3

type PendingAction struct{ Source, First, Last string }

// One lane for both annual and detail requests. Concurrent misses recheck
// the cache after acquiring the lane. Failed attempts never populate it.
type requestLane struct {
	busy     chan struct{}
	next     time.Time
	interval time.Duration
}

var exchangeLane = &requestLane{busy: make(chan struct{}, 1), interval: 500 * time.Millisecond}

type cachedValue[T any] struct {
	value T
	until time.Time
}
type exchangeCache[T any] struct {
	sync.Mutex
	entries map[string]cachedValue[T]
	lane    *requestLane
}

var annual = exchangeCache[map[string][][]string]{lane: exchangeLane}
var details = exchangeCache[[]string]{lane: exchangeLane}

func (c *exchangeCache[T]) drop(k string) { c.Lock(); defer c.Unlock(); delete(c.entries, k) }
func (c *exchangeCache[T]) lookup(k string) (T, bool) {
	c.Lock()
	defer c.Unlock()
	v, ok := c.entries[k]
	return v.value, ok && time.Now().Before(v.until)
}
func (c *exchangeCache[T]) get(ctx context.Context, k string, load func() (T, error)) (T, error) {
	var zero T
	var err error
	for attempt := 0; attempt < 3; attempt++ {
		if v, ok := c.lookup(k); ok {
			return v, nil
		}
		l := c.lane
		select {
		case <-ctx.Done():
			return zero, ctx.Err()
		case l.busy <- struct{}{}:
		}
		v, e := func() (T, error) {
			defer func() { <-l.busy }()
			if v, ok := c.lookup(k); ok {
				return v, nil
			}
			if delay := time.Until(l.next); delay > 0 {
				select {
				case <-ctx.Done():
					return zero, ctx.Err()
				case <-time.After(delay):
				}
			}
			if ctx.Err() != nil {
				return zero, ctx.Err()
			}
			v, e := load()
			l.next = time.Now().Add(l.interval)
			if e != nil {
				l.next = time.Now().Add(l.interval * (2 << attempt))
				return zero, e
			}
			c.Lock()
			if c.entries == nil {
				c.entries = map[string]cachedValue[T]{}
			}
			if len(c.entries) >= 4096 {
				for key, entry := range c.entries {
					if time.Now().After(entry.until) {
						delete(c.entries, key)
					}
				}
			}
			c.entries[k] = cachedValue[T]{v, time.Now().Add(time.Hour)}
			c.Unlock()
			return v, nil
		}()
		if e == nil {
			return v, nil
		}
		if ctx.Err() != nil {
			return zero, ctx.Err()
		}
		err = e
	}
	return zero, err
}
func matchesReference(r []string, cash, ratio float64) bool {
	before, b := number(r[3])
	ref, a := number(r[4])
	if !b || !a || before <= 0 || ref <= 0 || ratio <= 0 {
		return false
	}
	expected := (before - cash) / ratio
	if math.Abs(expected-ref) <= 0.005001 {
		return true
	}
	// Historical TWT49U tables also truncate to cents. Only accept this
	// alternative when the published total adjustment corroborates the cent.
	if len(r) < 6 {
		return false
	}
	adj, ok := number(r[5])
	return ok && adj > 0 && math.Floor(expected*100+1e-7) == math.Round(ref*100) && math.Floor((before-adj)*100+1e-7) == math.Round(ref*100)
}
func firstDate(d Distribution) string {
	if d.OfficialDay != "" {
		return d.OfficialDay
	}
	return d.Day
}
func (c *Corporate) alignSession(d *Distribution, complete bool) {
	if len(c.sessions) == 0 || d.Day < c.First {
		return
	}
	ts, _ := time.Parse(time.DateOnly, d.Day)
	i := sort.Search(len(c.sessions), func(i int) bool { return c.sessions[i] >= ts.Unix() })
	if i == len(c.sessions) {
		return
	}
	next := time.Unix(c.sessions[i], 0).UTC().Format(time.DateOnly)
	if next == d.Day {
		return
	}
	j := sort.Search(len(c.Events), func(i int) bool { return c.Events[i].Day >= d.Day })
	if j == len(c.Events) {
		return
	}
	v := c.Events[j]
	if v.Day != next || v.Official != "" {
		return
	}
	// Yahoo may report cash per new share, or omit the stock component.
	if complete {
		ratio := max(d.Split, 1.)
		cashMatch := math.Abs(d.Dividend-v.Dividend) < 0.0001 || math.Abs(d.Dividend/ratio-v.Dividend) < 0.0001
		splitMatch := d.Split > 0 && math.Abs(d.Split-v.Split) < 1e-6
		if !(cashMatch && (v.Split == 0 || splitMatch) || splitMatch && v.Dividend == 0) {
			return
		}
	}
	d.OfficialDay, d.Day = d.Day, next
}

// Refill a single failed official record without fetching quotes or rewriting snapshots.
func Refill(ctx context.Context, source, symbol, date string) (Distribution, error) {
	if !day(date) || len(symbol) == 0 || strings.TrimSpace(symbol) != symbol {
		return Distribution{}, errors.New("請指定代號及官方日期")
	}
	switch source {
	case "TWT49U", "TWTAUU", "exDailyQ", "revivt":
	default:
		return Distribution{}, errors.New("未知報表")
	}
	year, _ := strconv.Atoi(date[:4])
	rows, err := report(ctx, source, year)
	if err != nil {
		return Distribution{}, err
	}
	for _, r := range rows[symbol] {
		if rocDay(r[0]) == date {
			d, ok := officialEvent(ctx, source, r)
			if !ok {
				return Distribution{}, errors.New("明細或參考價未能核對，請確認特殊配發")
			}
			return d, nil
		}
	}
	return Distribution{}, errors.New("找不到指定官方事件")
}

// A failed share detail is not evidence of a zero share distribution.
func (c Corporate) MissingRatio(prev, day string) string {
	for _, v := range c.Events {
		if v.Incomplete && v.Split == 0 && v.Day <= day && (v.Day > prev && prev != "" || v.Day == day && prev == "") {
			return v.Official + " " + firstDate(v)
		}
	}
	return ""
}

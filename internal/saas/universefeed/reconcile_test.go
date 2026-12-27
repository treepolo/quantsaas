package universefeed

import (
	"context"
	"errors"
	"math"
	"os"
	"testing"
	"time"
)

func TestHolidayJulyLive(t *testing.T) {
	if os.Getenv("U6") != "1" {
		t.Skip()
	}
	for _, x := range []struct {
		id                     string
		cash, ratio, prev, ref float64
	}{
		{"2002", .35, 1, 23.15, 22.8}, {"4439", 4, 1, 106.5, 102.5}, {"9937", 2.1, 1, 66, 63.90}, {"1519", 6, 1.1, 940, 849.09}, {"2838", .2, 1.07, 16.5, 15.23}, {"5607", .9, 1.08, 60.4, 55.09}} {
		c, e := ActionsThrough(context.Background(), "TW/"+x.id, "2024-07-23", "2024-07-26", time.Now())
		s, d, _ := c.At("2024-07-23", "2024-07-26", "2024-07-26")
		s = max(1., s)
		var dates []Distribution
		for _, v := range c.Events {
			if v.Day > "2024-07-23" && v.Day <= "2024-07-26" {
				dates = append(dates, v)
			}
		}
		t.Log(x.id, dates, s, d, c.Notices, e)
		if e != nil || len(dates) != 1 || dates[0].Official != "TWT49U" || dates[0].Incomplete || math.Abs(s-x.ratio) > 1e-8 || math.Abs(s*d-x.cash) > 1e-7 || math.Abs(x.prev/s-d-x.ref) > .005001 || x.ratio == 1 && dates[0].Day != "2024-07-26" {
			t.Error(x.id)
		}
	}
}
func TestHolidayAlignment(t *testing.T) {
	c := Corporate{First: "2024-07-23", sessions: []int64{1721696400, 1721955600}, Events: []Distribution{{Day: "2024-07-26", Dividend: 4}}}
	d := Distribution{Official: "TWT49U", Day: "2024-07-25", Dividend: 4}
	c.mergeOfficial(d, true)
	if len(c.Events) != 1 || c.Events[0].OfficialDay != d.Day || len(c.Notices) > 0 {
		t.Fatal(c)
	}
	c.Events = []Distribution{{Day: "2024-07-26", Dividend: 3}}
	c.mergeOfficial(d, true)
	if len(c.Events) != 2 {
		t.Fatal(c)
	}
	c.sessions = []int64{1721696400, 1721869200, 1721955600}
	c.Events = []Distribution{{Day: "2024-07-26", Dividend: 4}}
	c.mergeOfficial(d, true)
	if len(c.Events) != 2 {
		t.Fatal(c)
	}
	c.mergeOfficial(d, false)
	if len(c.Pending) != 1 || !c.Events[0].Incomplete {
		t.Fatal(c)
	}
}
func TestExchangeRetries(t *testing.T) {
	lane := &requestLane{busy: make(chan struct{}, 1), interval: time.Millisecond}
	cache := exchangeCache[int]{lane: lane}
	n := 0
	var prev time.Time
	load := func() (int, error) {
		if time.Since(prev) < time.Millisecond {
			t.Fatal("too fast")
		}
		prev = time.Now()
		n++
		if n <= 4 {
			return 0, errors.New("temporary")
		}
		return 6, nil
	}
	if _, e := cache.get(context.Background(), "key", load); e == nil || n != 3 {
		t.Fatal(n)
	}
	for range 2 {
		if v, e := cache.get(context.Background(), "key", load); e != nil || v != 6 || n != 5 {
			t.Fatal(n, v, e)
		}
	}
}
func TestPendingRefill(t *testing.T) {
	r := []string{"113年07月25日", "1519", "", "940.00", "849.09", "", "權息", "933", "765", "", "", "1519,20240725"}
	if matchesReference(r, 6, 1) || !matchesReference(r, 6, 1.1) {
		t.Fatal("reference")
	}
	c := Corporate{Events: []Distribution{{Day: "2024-07-25", Dividend: 6}}}
	d := Distribution{Official: "TWT49U", Day: "2024-07-25"}
	c.mergeOfficial(d, false)
	if c.MissingRatio("2024-07-23", "2024-07-26") == "" || len(c.Pending) != 1 || c.Pending[0].First != d.Day {
		t.Fatal(c)
	}
	cache := exchangeCache[[]string]{lane: &requestLane{busy: make(chan struct{}, 1)}}
	previous := details.entries
	priorLane := details.lane
	details.entries = nil
	details.lane = cache.lane
	defer func() { details.entries = previous; details.lane = priorLane }()
	key := "https://www.twse.com.tw/rwd/zh/exRight/TWT49UDetail?STK_NO=1519&T1=20240725&response=json"
	_, _ = details.get(context.Background(), key, func() ([]string, error) { return []string{"1519", "", "6", "", "100", "", "0"}, nil })
	v, ok := officialEvent(context.Background(), "TWT49U", r)
	if !ok || v.Split != 1.1 || v.Dividend != 6 {
		t.Fatal(v)
	}
}
func TestPaidWithFreeShares(t *testing.T) {
	r := []string{"113/07/10", "X", "", "100", "85", "", "", "", "", "95", "75", "", "", "3", "100", "50000"}
	d, ok := officialEvent(context.Background(), "exDailyQ", r)
	if !ok || !d.PaidIssue || d.Split != 1.1 || d.Dividend != 3 || d.SignalFactor != 100./85 {
		t.Fatal(d)
	}
	c := Corporate{}
	c.mergeOfficial(d, ok)
	s, v, _ := c.At("2024-07-09", d.Day, d.Day)
	if len(c.Pending) != 0 || len(c.Notices) == 0 || math.Abs(s*v-3) > 1e-8 {
		t.Fatal(c)
	}
	r[13], r[14] = "0", "0"
	d, ok = officialEvent(context.Background(), "exDailyQ", r)
	if !ok || !d.PaidIssue || d.Split != 0 || d.Dividend != 0 {
		t.Fatal(d)
	}
}

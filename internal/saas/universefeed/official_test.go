package universefeed

import (
	"context"
	"math"
	"os"
	"testing"
	"time"
)

func TestSameDayDistribution(t *testing.T) {
	c := Corporate{Events: []Distribution{{Day: "2024-06-21", Split: 1.1, Dividend: 7.5}}}
	s, d, _ := c.At("2024-06-20", "2024-06-21", "2024-06-21")
	if math.Abs(189.5/s-d-165.45454545) > 1e-7 || math.Abs(d*s-7.5) > 1e-8 {
		t.Fatal(s, d)
	}
	up, low := Limits("2024-06-03", 1441, false)
	if up != 1585 || low != 1300 {
		t.Fatal(up, low)
	}
	c.mergeOfficial(Distribution{Day: "2024-06-03", Official: "TWT49U", Dividend: 14}, true)
	if len(c.Notices) != 1 || c.Events[0].Dividend != 14 {
		t.Fatal(c)
	}
}
func TestOfficialLive(t *testing.T) {
	if os.Getenv("U5") != "1" {
		t.Skip()
	}
	ctx := context.Background()
	for _, x := range []struct {
		src, id, day      string
		split, div, upper float64
	}{
		{"TWT49U", "2548", "2024-06-21", 1.1, 7.5, 181.5}, {"TWT49U", "3443", "2024-06-03", 0, 14, 1585},
		{"TWTAUU", "3432", "2024-01-22", .54065419, 0, 21.65}, {"exDailyQ", "6788", "2024-06-04", 0, 6, 154.5}, {"revivt", "3064", "2024-02-05", .3, 0, 39.05}} {
		rows, e := report(ctx, x.src, 2024)
		if e != nil {
			t.Error(x.src, e)
			continue
		}
		matched := false
		for _, r := range rows[x.id] {
			if rocDay(r[0]) != x.day {
				continue
			}
			matched = true
			d, ok := officialEvent(ctx, x.src, r)
			if !ok || math.Abs(d.Split-x.split) > 1e-8 || d.Dividend != x.div || d.Upper != x.upper {
				t.Error(x.id, d, ok)
			} else {
				t.Log(x.id, d)
			}
		}
		if !matched {
			t.Error("missing", x.id)
		}
	}
	a, e := ActionsThrough(ctx, "TW/2548", "2024-06-01", "2024-06-30", time.Now())
	s, d, _ := a.At("2024-06-20", "2024-06-21", "2024-06-21")
	if e != nil || math.Abs(189.5/s-d-165.45454545) > 1e-7 {
		t.Error(e, s, d)
	}
}

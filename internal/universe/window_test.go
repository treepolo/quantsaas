package universe

import (
	"fmt"
	"math"
	"reflect"
	"testing"
)

func TestStreamingExtrema(t *testing.T) {
	frames := []Frame{}
	for i, x := range []float64{10, 12, 9, 8, 7, 10, 17, 13, 7, 11, 8, 23} {
		frames = append(frames, Frame{fmt.Sprintf("2020-05-%02d", i+1), []Price{bar("A", x)}})
	}
	for _, direction := range []string{"up", "down"} {
		spec := EventSpec{Direction: direction, Horizon: 3, Trigger: "x"}
		nodes := []Expr{{ID: "x", Op: "close"}}
		a, e := Explore(nodes, spec, frames)
		if e != nil {
			t.Fatal(e)
		}
		scan, _ := NewEventScan(nodes, spec)
		if scan.Add(frames[:7]) != nil || scan.Add(frames[7:]) != nil {
			t.Fatal("stream")
		}
		b, e := scan.Result()
		if e != nil || !reflect.DeepEqual(a, b) || len(a.Cases) != 9 {
			t.Fatal(a, b)
		}
		sign := 1.
		if direction == "down" {
			sign = -1
		}
		for i, hit := range a.Cases {
			high, low := 0., 0.
			for _, f := range frames[i+1 : i+4] {
				v := sign * (f.Bars[0].Close/frames[i].Bars[0].Close - 1)
				high = math.Max(high, v)
				low = math.Min(low, v)
			}
			if high != hit.Move || low != hit.Adverse {
				t.Fatal(i, hit)
			}
		}
	}
}

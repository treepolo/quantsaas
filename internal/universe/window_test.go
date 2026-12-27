package universe

import (
	"fmt"
	"math"
	"reflect"
	"testing"
)

func TestTriggerEvidenceIsolation(t *testing.T) {
	nodes := []Expr{{ID: "c", Op: "close"}, {ID: "k", Op: "constant", Value: 6}, {ID: "below", Op: "lt", Args: []string{"c", "k"}}, {ID: "above", Op: "gt", Args: []string{"c", "k"}}, {ID: "cross", Op: "then", Args: []string{"below", "above"}, N: 1}}
	for _, last := range []float64{1, 99} {
		f := []Frame{{"2021-12-29", []Price{bar("X", 4)}}, {"2021-12-30", []Price{bar("X", 7)}}, {"2021-12-31", []Price{bar("X", 9)}}, {"2022-01-03", []Price{bar("X", last)}}}
		r, e := Explore(nodes, EventSpec{Direction: "up", Kind: "trigger", Trigger: "cross", Horizon: 1}, f)
		if e != nil || r.Controls != r.Triggers || len(r.Cases) != 1 || r.Cases[0].TriggerDay != "2021-12-30" || r.Cases[0].ExecutionDay != "2021-12-31" {
			t.Fatal("misdated signal", e, r)
		}
	}
}
func TestYearBoundaryCausality(t *testing.T) {
	dates := []string{"2023-12-27", "2023-12-28", "2023-12-29", "2024-01-02", "2024-01-03", "2024-01-04", "2024-01-05"}
	nodes := []Expr{{ID: "c", Op: "close"}, {ID: "lag", Op: "lag", Args: []string{"c"}, N: 1}, {ID: "x", Op: "lt", Args: []string{"c", "lag"}}}
	spec := EventSpec{Direction: "up", Trigger: "x", Horizon: 2}
	var original Report
	for pass, last := range []float64{14, 0.5} {
		frames := []Frame{}
		b, err := NewBook(fixture(), true)
		if err != nil {
			t.Fatal(err)
		}
		for i, p := range []float64{10, 8, 7, 11, 10, 12, last} {
			f := Frame{dates[i], []Price{bar("A", p), bar("B", 9)}}
			frames = append(frames, f)
			if err := b.Step(f, 10); err != nil {
				t.Fatal(err)
			}
		}
		report := b.Result()
		if pass == 0 {
			original = report
		} else if !reflect.DeepEqual(original.Ledger[:6], report.Ledger[:6]) {
			t.Fatal("future close changed previous orders")
		}
		want, err := Explore(nodes, spec, frames)
		if err != nil || len(want.Cases) == 0 {
			t.Fatal(err, want)
		}
		for cut := 1; cut < len(frames); cut++ {
			scan, err := NewEventScan(nodes, spec)
			if err != nil {
				t.Fatal(err)
			}
			for _, part := range [][]Frame{frames[:cut], frames[cut:]} {
				if err := scan.Add(part); err != nil {
					t.Fatal(err)
				}
			}
			got, err := scan.Result()
			if err != nil || !reflect.DeepEqual(got, want) {
				t.Fatal("split", cut, err)
			}
		}
	}
}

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

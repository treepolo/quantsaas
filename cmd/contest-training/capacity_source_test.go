//go:build capacity && windows

package main

import (
	"encoding/gob"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	train "quantsaas/internal/saas/contesttrain"
	feed "quantsaas/internal/saas/universefeed"
	u "quantsaas/internal/universe"
	"slices"
	"sort"
	"testing"
	"time"
)

// This fixture is intentionally bound to the reviewed training job. Never query
// a floating latest run, print bars, submit a job or open the application DB.
const (
	fixture = ".cache/stage2time/run1.gob"
	digest1 = "e84e0e615ee20192daefa21577568de15d6982940755dca335128bcf308a48ff"
	source1 = "d6af6055169a925c481b262a68aaafe4078a069c890d37f0a7bf7f9de64dd458"
)

type position struct {
	Bar           int
	Offset, Roles uint8
}
type sampleStock struct {
	O, H, L, C []float64
	Days       []int
	Start      int
	Refs       []position
}
type sample struct {
	Digest   string
	Calendar []string
	Stocks   []sampleStock
}
type eventInput struct {
	Symbol, Source, Edition, Status string
	Calendar                        []string
	Grid                            u.SegmentGrid
	Close                           []float64
	Anchors                         []int
	Rallies                         []struct{ Start, Peak int }
	Pauses                          []struct{ First int }
}

func check(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}
func TestCapacityPrepare(t *testing.T) {
	t.Chdir("../..")
	token := os.Getenv("QUANTSAAS_API_TOKEN")
	if token == "" {
		t.Fatal("login required")
	}
	client := http.Client{Timeout: 20 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	var api time.Duration
	get := func(path string, out any) {
		start := time.Now()
		req, err := http.NewRequest("GET", "http://127.0.0.1:8080/api/v1/lab/universe/runs/1"+path, nil)
		check(t, err)
		req.Header.Set("Authorization", "Bearer "+token)
		resp, err := client.Do(req)
		check(t, err)
		defer resp.Body.Close()
		if resp.StatusCode != 200 {
			t.Fatalf("job #1 HTTP %d", resp.StatusCode)
		}
		check(t, json.NewDecoder(resp.Body).Decode(out))
		api += time.Since(start)
	}
	now := time.Now()
	var meta struct {
		Run struct {
			Status, Kind, Digest, Version string
			Done, Total                   int
		}
		Input struct{ Source string }
	}
	get("?input=1", &meta)
	r := meta.Run
	if r.Status != "completed" || r.Kind != "segments" || r.Digest != digest1 || r.Version != "universe-6" || r.Done != 1707 || r.Total != 1707 || meta.Input.Source != source1 {
		t.Fatal("wrong run")
	}
	idx, err := train.Open(train.Root, train.ArchiveOwner, source1)
	check(t, err)
	cal := idx.Calendar
	warm := sort.SearchStrings(cal, train.Start)
	if len(idx.Members) != r.Total || len(cal) != 1478 || warm != 250 || cal[0] < "2012-01-01" || cal[len(cal)-1] > "2017-12-31" {
		t.Fatal("wrong calendar")
	}
	out := sample{Digest: digest1, Calendar: cal}
	var observed, anchors, visits, unique, bars, rallies, pauses, weighted int
	for i, m := range idx.Members {
		var page struct {
			Rows []struct {
				Candidate int
				Status    string
				Detail    []eventInput
			}
		}
		get(fmt.Sprintf("/results?offset=%d&limit=1&detail=1", i), &page)
		if len(page.Rows) != 1 || page.Rows[0].Candidate != i || page.Rows[0].Status != "valid" || len(page.Rows[0].Detail) != 1 {
			t.Fatalf("wrong row %d", i)
		}
		d := page.Rows[0].Detail[0]
		stock, err := train.Load(train.Root, train.ArchiveOwner, m)
		check(t, err)
		series, err := train.Path(cal, stock)
		check(t, err)
		if d.Source != source1 || d.Edition != train.Edition || d.Symbol != m.Symbol || !slices.Equal(d.Calendar, cal[warm:]) || !slices.Equal(d.Grid.Offsets, u.TrainingGrid().Offsets) || !slices.Equal(d.Close, series.Close) || d.Status != series.Status {
			t.Fatalf("source mismatch %d", i)
		}
		var s sampleStock
		// Preserve the official signal adjustment across the warm-up boundary.
		ord := make([]int, len(cal))
		scale, prev, a := 1.0, "", 0
		for _, b := range stock.Bars {
			if b.C == 0 {
				continue
			}
			day := cal[b.I]
			for a < len(stock.Events) && stock.Events[a].Day <= day {
				ev := stock.Events[a]
				a++
				if prev == "" && ev.Day != day {
					continue
				}
				act := feed.Corporate{Events: []feed.Distribution{ev.Distribution}}
				split, div, _ := act.At(prev, day, "")
				scale = (u.Price{Close: b.C, Split: split, Dividend: div, SignalFactor: ev.SignalFactor}).SignalScale(scale)
			}
			prev = day
			if b.I < warm {
				s.Start++
			} else if b.C*scale != d.Close[b.I-warm] {
				t.Fatal("adjustment mismatch")
			}
			s.Days = append(s.Days, b.I)
			s.O = append(s.O, b.O*scale)
			s.H = append(s.H, b.H*scale)
			s.L = append(s.L, b.L*scale)
			s.C = append(s.C, b.C*scale)
			ord[b.I] = len(s.C)
		}
		roles := make([]uint8, len(d.Calendar))
		for _, e := range d.Rallies {
			roles[e.Start] |= 1
			roles[e.Peak] |= 2
		}
		for _, e := range d.Pauses {
			roles[e.First] |= 4
		}
		covered := make([]bool, len(s.C))
		for _, j := range d.Anchors {
			if roles[j] == 0 {
				t.Fatal("unclassified anchor")
			}
			for k, off := range d.Grid.Offsets {
				day := warm + j + off
				if day < warm || day >= len(cal) || ord[day] == 0 {
					continue
				}
				n := ord[day] - 1
				s.Refs = append(s.Refs, position{n, uint8(k), roles[j]})
				for bits := roles[j]; bits != 0; bits &= bits - 1 {
					weighted++
				}
				if !covered[n] {
					unique++
					covered[n] = true
				}
			}
		}
		bars += len(s.C)
		observed += len(s.C) - s.Start
		anchors += len(d.Anchors)
		visits += len(s.Refs)
		rallies += len(d.Rallies)
		pauses += len(d.Pauses)
		out.Stocks = append(out.Stocks, s)
	}
	if observed != 1873975 || anchors != 90884 || visits != 2130287 || rallies != 27992 || pauses != 470487 {
		t.Fatalf("incomplete %d %d %d %d %d", observed, anchors, visits, rallies, pauses)
	}
	f, err := os.Create(fixture)
	check(t, err)
	check(t, gob.NewEncoder(f).Encode(out))
	check(t, f.Close())
	t.Logf("prepare=%.3fs api=%.3fs stocks=%d bars=%d train=%d anchors=%d valid=%d unique=%d role_visits=%d", time.Since(now).Seconds(), api.Seconds(), len(out.Stocks), bars, observed, anchors, visits, unique, weighted)
}
func loadSample(t *testing.T) sample {
	t.Helper()
	t.Chdir("../..")
	f, e := os.Open(fixture)
	check(t, e)
	defer f.Close()
	var a sample
	check(t, gob.NewDecoder(f).Decode(&a))
	if a.Digest != digest1 || len(a.Calendar) != 1478 || len(a.Stocks) != 1707 || a.Calendar[0] < "2012-01-01" || a.Calendar[len(a.Calendar)-1] > "2017-12-31" {
		t.Fatal("invalid sample")
	}
	return a
}

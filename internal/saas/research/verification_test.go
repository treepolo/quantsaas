package research

import (
	"context"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	core "quantsaas/internal/researchcore"
	"reflect"
	"runtime"
	"testing"
	"time"
)

func TestFactorContributions(t *testing.T) {
	q, b, _ := sample(t)
	q.Axes = nil
	m := q.Plan["models"].([]any)[0].(map[string]any)
	engine := m["engines"].([]any)[0].(map[string]any)
	f := engine["factors"].([]any)[0]
	engine["entryMode"] = "and"
	engine["exitMode"] = "or"
	engine["factors"] = []any{f, f}
	q.Kind = "engine"
	s, e := NewStudy(q, b)
	if e != nil {
		t.Fatal(e)
	}
	r, e := s.Contributions(context.Background(), 0, "a")
	if e != nil || len(r.Differences) != 2 || len(r.Overlap) != 2 {
		t.Fatal(r, e)
	}
	for _, d := range r.Differences {
		if d.Risk != 0 || d.Excess != 0 || d.Trades != 0 || d.Error != "" {
			t.Fatal(d)
		}
	}
	for _, o := range r.Overlap {
		if o.Both == 0 || o.Left != 0 || o.Right != 0 || o.Valid != 78 {
			t.Fatal(o)
		}
	}
}
func TestHistoricalProgress(t *testing.T) {
	root := os.Getenv("S6ROOT")
	if root == "" {
		t.Skip("local input snapshot")
	}
	var snapshot struct {
		Series map[string][]struct {
			Time                           int64 `json:"time_ms"`
			Open, High, Low, Close, Volume float64
		}
	}
	data, e := os.ReadFile(filepath.Join(root, "input.json"))
	if e != nil {
		t.Fatal(e)
	}
	if e = json.Unmarshal(data, &snapshot); e != nil {
		t.Fatal(e)
	}
	q, b, db := sample(t)
	q.Instruments = []string{"QQQ", "SP500TR", "SOX"}
	for _, key := range q.Instruments {
		for _, r := range snapshot.Series[key] {
			b[key] = append(b[key], core.Bar{Time: r.Time / 1000, Open: r.Open, High: r.High, Low: r.Low, Close: r.Close, Volume: r.Volume})
		}
	}
	delete(b, "a")
	q.Axes[0].Values = nil
	q.Axes[1].Values = nil
	q.Axes = append(q.Axes, Axis{Path: "behavior.leverage"})
	q.Budget = 32
	s, e := NewStudy(q, b)
	if e != nil {
		t.Fatal(e)
	}
	ctx := context.Background()
	var memory runtime.MemStats
	runtime.ReadMemStats(&memory)
	initial := memory.TotalAlloc
	start := time.Now()
	cold, e := s.Run(ctx, db, 1)
	if e != nil {
		t.Fatal(e)
	}
	first := time.Since(start)
	runtime.ReadMemStats(&memory)
	allocation := memory.TotalAlloc - initial
	start = time.Now()
	continued, e := s.Run(ctx, db, 1)
	if e != nil {
		t.Fatal(e)
	}
	resume := time.Since(start)
	s.Budget = 64
	start = time.Now()
	direct, e := s.Run(ctx, db, 2)
	if e != nil {
		t.Fatal(e)
	}
	full := time.Since(start)
	if !reflect.DeepEqual(direct, continued) || cold.Done != 32 || direct.Done != 64 {
		t.Fatal("historical replay differs")
	}
	for _, v := range continued.Points {
		if v.Error != "" || math.IsNaN(v.Excess) {
			t.Fatal(v)
		}
	}
	s.Budget = -1
	start = time.Now()
	cached, e := s.Run(ctx, db, 1)
	if e != nil || !reflect.DeepEqual(cached, continued) {
		t.Fatal(e)
	}
	t.Logf("3 instruments cold 32 %s, allocated %d bytes, resume 32 %s, cold 64 %s, read 64 %s", first, allocation, resume, full, time.Since(start))
}

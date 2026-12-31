package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"

	"github.com/gin-gonic/gin"

	train "quantsaas/internal/saas/contesttrain"
	"quantsaas/internal/saas/store"
	feed "quantsaas/internal/saas/universefeed"
	u "quantsaas/internal/universe"
)

// The input names one immutable, bounded source. A role, date range,
// stock selector, or a file path is not an accepted override.
type segmentTask struct {
	owner uint
	hash  string
	index train.Index
}

func buildSegments(owner uint, raw json.RawMessage) (universeTask, error) {
	var req struct{ Source string }
	if err := decodeUniverse(raw, &req); err != nil {
		return nil, err
	}
	idx, err := train.Open(train.Root, owner, req.Source)
	if err != nil {
		return nil, err
	}
	if len(idx.Calendar) == sort.SearchStrings(idx.Calendar, train.Start) {
		return nil, errors.New("缺少訓練日")
	}
	return &segmentTask{owner, req.Source, idx}, nil
}

type segmentSummary struct {
	Symbol, Period, Role string
	u.SegmentCounts
	Unquoted, Flags, Actions, GapRallies int
}
type segmentTotals struct {
	u.SegmentCounts
	Stocks, WithRallies, WithPauses, Unquoted, Flags, Actions, GapRallies int
}

func (s *segmentTotals) add(x segmentSummary) {
	s.Stocks++
	if x.Rallies > 0 {
		s.WithRallies++
	}
	if x.Pauses > 0 {
		s.WithPauses++
	}
	s.Unquoted += x.Unquoted
	s.Flags += x.Flags
	s.Actions += x.Actions
	s.GapRallies += x.GapRallies
	s.Rallies += x.Rallies
	s.Groups += x.Groups
	s.RawRallies += x.RawRallies
	s.OpenCuts += x.OpenCuts
	s.Highs += x.Highs
	s.Pauses += x.Pauses
	s.RawPauses += x.RawPauses
	s.Checks += x.Checks
	s.Reached += x.Reached
	s.Stalled += x.Stalled
	s.Unknown += x.Unknown
	s.Anchors += x.Anchors
	s.Positions += x.Positions
	s.Available += x.Available
	s.Outside += x.Outside
	s.Missing += x.Missing
	s.Observed += x.Observed
	s.Absent += x.Absent
}

type segmentDetail struct {
	Symbol, Source, Edition string
	Calendar                []string
	Grid                    u.SegmentGrid
	train.Series
	u.SegmentEvidence
	Actions []feed.TrainingAction
}

func (t *segmentTask) Count() int { return len(t.index.Members) }
func (t *segmentTask) Step(i int) (string, any, any, error) {
	m := t.index.Members[i]
	stock, e := train.Load(train.Root, t.owner, m)
	if e != nil {
		return "", nil, nil, e
	}
	cal := t.index.Calendar
	series, e := train.Path(cal, stock)
	if e != nil {
		return "", nil, nil, e
	}
	evidence, n, e := u.SegmentEvents(series.Close)
	if e != nil {
		return "", nil, nil, e
	}
	dates := cal[sort.SearchStrings(cal, train.Start):]
	if n.Checks != n.Reached+n.Stalled+n.Unknown || n.Observed+n.Absent != len(dates) || n.Available+n.Outside+n.Missing != n.Positions || n.Positions != len(u.TrainingGrid().Offsets)*n.Anchors {
		return "", nil, nil, errors.New("事件覆蓋不平衡")
	}
	row := segmentSummary{Symbol: stock.Symbol, Role: "train", Period: train.Start + " – " + train.End, SegmentCounts: n, Unquoted: strings.Count(series.Status, "X"), Flags: len(series.Flags), Actions: len(stock.Events)}
	for _, r := range evidence.Rallies {
		if r.Missing > 0 {
			row.GapRallies++
		}
	}
	d := segmentDetail{stock.Symbol, t.hash, t.index.Edition, dates, u.TrainingGrid(), series, evidence, stock.Events}
	state := "valid"
	if n.Observed == 0 {
		state = "gap"
	}
	return state, row, []segmentDetail{d}, nil
}

// Per-stock views keep CLI answers small, including the full daily control
// population and the 24 relative positions around an arbitrary anchor.
func segmentTrace(c *gin.Context, r store.UniverseRun, item store.UniverseResult, from, limit int) {
	var details []segmentDetail
	if json.Unmarshal(item.Detail, &details) != nil || len(details) != 1 {
		c.Status(409)
		return
	}
	d := details[0]
	if len(d.Calendar) != len(d.Close) || len(d.Status) != len(d.Close) {
		c.Status(409)
		return
	}
	if x := c.Query("symbol"); x != "" && x != d.Symbol {
		c.Status(404)
		return
	}
	date := c.Query("date")
	match := func(i int) bool { return date == "" || d.Calendar[i] == date }
	rows := make([]any, 0, limit)
	total := 0
	add := func(row any) {
		if total >= from && len(rows) < limit {
			rows = append(rows, row)
		}
		total++
	}
	point := func(i int) gin.H {
		if i < 0 || i >= len(d.Close) {
			return gin.H{"status": "outside"}
		}
		x := gin.H{"date": d.Calendar[i], "status": string(d.Status[i])}
		if d.Close[i] > 0 {
			x["close"] = d.Close[i]
		}
		return x
	}
	view := c.Query("view")
	if view == "" {
		view = "rallies"
	}
	switch view {
	case "rallies":
		for _, v := range d.Rallies {
			if !match(v.Start) && !match(v.Peak) {
				continue
			}
			var cuts []gin.H
			for _, k := range v.Cuts {
				x := gin.H{"drawdown": k.Drawdown, "rise": d.Grid.Rise[:k.Levels], "confirmed": nil}
				if k.Confirmed >= 0 {
					x["confirmed"] = d.Calendar[k.Confirmed]
				}
				cuts = append(cuts, x)
			}
			add(gin.H{"start": point(v.Start), "peak": point(v.Peak), "group": v.Group, "missing": v.Missing, "cuts": cuts})
		}
	case "pauses":
		for _, v := range d.Pauses {
			if !match(v.First) && !match(v.Peak) {
				continue
			}
			add(gin.H{"first": d.Calendar[v.First], "last": d.Calendar[v.Last], "peak": d.Calendar[v.Peak], "end": d.Calendar[v.End], "days": v.Days, "keys": v.Keys})
		}
	case "highs":
		for _, h := range d.Highs {
			if match(h.At) {
				windows := make([]gin.H, len(h.Windows))
				for i, w := range h.Windows {
					windows[i] = gin.H{"days": d.Grid.Days[i], "observed": w.Observed, "best": nil}
					if w.Best >= 0 {
						windows[i]["best"] = point(w.Best)
					}
				}
				add(gin.H{"high": point(h.At), "levels": h.Levels, "windows": windows})
			}
		}
	case "path":
		for i := range d.Calendar {
			if match(i) {
				add(point(i))
			}
		}
	case "positions":
		i := sort.SearchStrings(d.Calendar, date)
		if date == "" || i >= len(d.Calendar) || d.Calendar[i] != date {
			c.Status(400)
			return
		}
		for _, delta := range d.Grid.Offsets {
			p := point(i + delta)
			p["offset"] = delta
			add(p)
		}
	case "flags":
		for _, f := range d.Flags {
			if date == "" || date == f.Day {
				add(f)
			}
		}
	case "actions":
		for _, a := range d.Actions {
			if date == "" || date == a.Day {
				add(a)
			}
		}
	default:
		c.Status(400)
		return
	}
	c.JSON(200, gin.H{"run": r.ID, "candidate": item.Step, "symbol": d.Symbol, "source": d.Source, "view": view, "total": total, "from": from, "rows": rows, "url": fmt.Sprintf("/universe?tab=records&run=%d&step=%d", r.ID, item.Step)})
}

package api

import (
	"encoding/json"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
	train "quantsaas/internal/saas/contesttrain"
	r "quantsaas/internal/saas/reversal"
	"quantsaas/internal/saas/store"
)

type reverseInput struct {
	Run     uint
	Archive string
}
type reverseTask struct {
	view      *r.View
	index     *r.Index
	coverage  r.Coverage
	profiles  r.Checkpoint
	counts    r.Counts
	relations r.Relations
}
type reverseFamily struct {
	Profile    r.ProfileGroup
	Statistics r.Group
}
type reverseSummary struct {
	Name     string
	Count    int
	Coverage *r.Coverage `json:",omitempty"`
}

func sourceReverse(db *gorm.DB, owner uint, raw json.RawMessage) (reverseInput, error) {
	var in reverseInput
	if owner != train.ArchiveOwner || decodeUniverse(raw, &in) != nil || in.Run != 1 || !r.ManifestID(in.Archive) {
		return in, r.Err
	}
	var prev store.UniverseRun
	if tx := db.Where("owner=? AND id=? AND kind=? AND version=? AND digest=? AND status=? AND done=? AND total=?", owner, in.Run, "segments", universeVersion, r.Digest, "completed", r.Stocks, r.Stocks).Limit(1).Find(&prev); tx.Error != nil || tx.RowsAffected != 1 {
		return in, r.Err
	}
	var x struct{ Source string }
	if decodeUniverse(prev.Input, &x) != nil || x.Source != r.Source {
		return in, r.Err
	}
	return in, nil
}
func openReverse(db *gorm.DB, owner uint, raw json.RawMessage) (*r.View, *r.Index, reverseInput, error) {
	in, e := sourceReverse(db, owner, raw)
	if e != nil {
		return nil, nil, in, e
	}
	files, e := r.Mount(r.Dir, in.Archive)
	if e != nil {
		return nil, nil, in, e
	}
	v := &r.View{Root: r.Dir, Catalog: files}
	index, e := v.Index()
	if e != nil {
		return nil, nil, in, e
	}
	return v, &index, in, nil
}

// The only input is a sealed local archive ID tied to the training run. Never
// accept paths, arbitrary labels, user-supplied scores or market/date overrides.
func buildReverse(db *gorm.DB) universeBuilder {
	return func(owner uint, raw json.RawMessage) (universeTask, error) {
		v, idx, in, e := openReverse(db, owner, raw)
		if e != nil {
			return nil, e
		}
		t := &reverseTask{view: v, index: idx, coverage: idx.Coverage(in.Archive)}
		if v.JSON("profiles.json", &t.profiles) != nil || v.JSON("counts.json", &t.counts) != nil || v.JSON("relations.json", &t.relations) != nil || t.profiles.Check() != nil || t.counts.Check(&t.profiles) != nil || t.relations.Check() != nil {
			return nil, r.Err
		}
		t.profiles.Files = nil
		t.counts.Files = nil
		return t, nil
	}
}
func (t *reverseTask) Count() int { return r.Results }
func (t *reverseTask) Step(i int) (string, any, any, error) {
	switch {
	case i >= 0 && i < r.Families:
		g := t.counts.Groups[i]
		header := reverseSummary{Name: g.Name, Count: g.Directions[0].Columns}
		if i == 0 {
			header.Coverage = &t.coverage
		}
		return "valid", header, []reverseFamily{{t.profiles.Groups[i], g}}, nil
	case i == r.Families:
		if t.view != nil {
			reverseSlot <- struct{}{}
			defer func() { <-reverseSlot }()
			if e := t.relations.WindowControls(t.index, func(s int) ([]r.Bar, error) { return t.view.Series(t.index.Members[s]) }); e != nil {
				return "", nil, nil, e
			}
		}
		return "valid", reverseSummary{Name: "共同條件與先後", Count: len(t.relations.Scales)}, t.relations.Scales, nil
	case i == r.Families+1:
		return "valid", reverseSummary{Name: "停滯後續", Count: len(t.relations.Highs)}, t.relations.Highs, nil
	}
	return "", nil, nil, r.Err
}

// Keep large on-demand lookups serial on the local machine.
var reverseSlot = make(chan struct{}, 1)

// Slot-guarded, single training date cache. The owner and the sealed manifest
// are checked before each page, including hits in this cache.
var lastReverse struct {
	archive string
	day     *r.Matrix
}

func (q *universeQueue) reverse(c *gin.Context) {
	parent := getUniverse(c)
	if parent.Kind != "reverse" || parent.Status != "completed" || parent.Total != r.Results || parent.Done != r.Results || parent.Owner != train.ArchiveOwner {
		c.Status(404)
		return
	}
	args := c.Request.URL.Query()
	view := c.DefaultQuery("view", "column")
	allowed := map[string][]string{
		"match": {"family", "way", "symbol", "date", "from", "limit"}, "column": {"column", "role", "way"}, "trace": {"column", "role", "way", "symbol", "date", "from", "limit"},
		"scale": {"n"}, "stalls": {"days", "level"}, "family": {"family"},
	}
	keys, ok := allowed[view]
	if !ok {
		c.Status(400)
		return
	}
	valid := map[string]bool{"view": true}
	for _, k := range keys {
		valid[k] = true
	}
	for k, x := range args {
		if !valid[k] || len(x) != 1 {
			c.Status(400)
			return
		}
	}
	parse := func(k string, fallback, min, max int) int {
		if !args.Has(k) {
			return fallback
		}
		x, e := strconv.Atoi(args.Get(k))
		if e != nil || x < min || x > max {
			ok = false
		}
		return x
	}
	id := parse("column", r.ID(9, 20, 0, 0, 0), 0, r.Columns-1)
	role := parse("role", 0, 0, 2)
	way := parse("way", 0, 0, 1)
	n := parse("n", 20, 2, 240)
	fam := parse("family", 9, 0, r.Families-1)
	maxFrom := r.Days
	if view == "match" {
		maxFrom = r.Columns
	}
	from := parse("from", 0, 0, maxFrom)
	limit := parse("limit", 25, 1, 200)
	days := parse("days", 0, 1, 120)
	level := parse("level", 0, 1, 20)
	date := args.Get("date")
	symbol := args.Get("symbol")
	if view == "match" && !args.Has("family") {
		fam = -1
	}
	if view == "match" && date == "" {
		ok = false
	}
	stockMode := view == "trace" || view == "match"
	if !ok || stockMode && (len(symbol) != 4 || date != "" && (len(date) != 10 || date < train.Start || date > train.End)) {
		c.Status(400)
		return
	}
	if _, e := sourceReverse(q.db, parent.Owner, parent.Input); e != nil {
		c.Status(409)
		return
	}
	select {
	case reverseSlot <- struct{}{}:
		defer func() { <-reverseSlot }()
	case <-c.Request.Context().Done():
		return
	}
	load := func(step int, dst any) error {
		var row store.UniverseResult
		tx := q.db.Select("detail").Where("run_id=? AND step=? AND state=?", parent.ID, step, "valid").Limit(1).Find(&row)
		if tx.Error != nil || tx.RowsAffected != 1 {
			return r.Err
		}
		return json.Unmarshal(row.Detail, dst)
	}
	switch view {
	case "scale":
		var records []r.Scale
		if load(r.Families, &records) != nil || len(records) != 239 || records[n-2].Period != n {
			c.Status(409)
			return
		}
		c.JSON(200, gin.H{"shapes": r.PatternNames, "scale": records[n-2]})
	case "stalls":
		var records []r.PauseTable
		if load(r.Families+1, &records) != nil || len(records) != 63 {
			c.Status(409)
			return
		}
		results := []r.PauseTable{}
		for _, a := range records {
			if (days == 0 || a.Days == days) && (level == 0 || a.Level == level) {
				results = append(results, a)
			}
		}
		if len(results) == 0 {
			c.Status(400)
			return
		}
		c.JSON(200, results)
	case "family":
		var items []reverseFamily
		if load(fam, &items) != nil || len(items) != 1 || items[0].Profile.Family != fam {
			c.Status(409)
			return
		}
		c.JSON(200, items[0])
	default:
		v, i, in, e := openReverse(q.db, parent.Owner, parent.Input)
		if e != nil {
			c.JSON(409, gin.H{"error": r.Err.Error()})
			return
		}
		if stockMode && (i.StockFor(symbol) < 0 || date != "" && i.Day(date) < 0) {
			c.Status(400)
			return
		}
		var value any
		if view == "match" {
			x := lastReverse.day
			if lastReverse.archive != in.Archive || x == nil || x.Symbol != symbol || x.Date != date {
				lastReverse.day = nil
				x, e = v.Invert(i, symbol, date)
				if e != nil {
					c.JSON(422, gin.H{"error": "該日或前一交易日沒有報價，或資料驗證失敗"})
					return
				}
				lastReverse.archive = in.Archive
				lastReverse.day = x
			}
			value = x.Page(fam, way, from, limit)
		} else if view == "trace" {
			value, e = v.Trace(i, symbol, date, id, role, way, from, limit)
		} else {
			value, e = v.Detail(i, id, role, way)
		}
		if e != nil {
			c.JSON(http.StatusConflict, gin.H{"error": r.Err.Error()})
			return
		}
		c.JSON(200, value)
	}
}

package api

import (
	"encoding/json"
	"fmt"
	"github.com/gin-gonic/gin"
	"quantsaas/internal/saas/store"
	structures "quantsaas/internal/saas/structures"
	feed "quantsaas/internal/saas/universefeed"
	"sort"
	"strings"
	"time"
)

func (q *universeQueue) sources(c *gin.Context) {
	rows := []gin.H{}
	var jobs []store.UniverseRun
	tx := q.db.Where("owner = ? AND kind = ? AND done > 0", currentUserID(c), "fetch")
	if before := c.Query("before"); before != "" {
		tx = tx.Where("id < ?", before)
	}
	if tx.Omit("input").Order("id DESC").Limit(40).Find(&jobs).Error != nil {
		c.Status(500)
		return
	}
	for _, r := range jobs {
		rows = append(rows, gin.H{"id": r.ID, "count": r.Done, "updated": r.UpdatedAt, "status": r.Status})
	}
	c.JSON(200, rows)
}

func (q *universeQueue) dataset(c *gin.Context) {
	var spec struct {
		Runs      []uint
		Symbols   []string
		Benchmark string
	}
	if c.ShouldBindJSON(&spec) != nil || len(spec.Runs) == 0 || len(spec.Symbols) == 0 {
		c.JSON(400, gin.H{"error": "請選擇來源與股票代號"})
		return
	}
	owner := currentUserID(c)
	archive := universeArchive(owner)
	members := map[string]string{}
	expected := map[string]bool{}
	for _, s := range spec.Symbols {
		expected[s] = true
	}
	corporate := map[string]feed.Corporate{}
	ranges := map[string][2]string{}
	bmk := map[string]float64{}
	vintages := map[string]string{}
	first, last := "", ""
	var hashes []string
	for _, id := range spec.Runs {
		var run store.UniverseRun
		if id == 0 || q.db.Where("id = ? AND owner = ? AND kind = ?", id, owner, "fetch").First(&run).Error != nil {
			c.Status(404)
			return
		}
		var rows []store.UniverseResult
		if q.db.Select("state", "summary").Where("run_id = ?", id).Order("step").Find(&rows).Error != nil {
			c.Status(500)
			return
		}
		for _, row := range rows {
			var rec struct{ Manifest string }
			if json.Unmarshal(row.Summary, &rec) != nil {
				c.Status(409)
				return
			}
			if rec.Manifest == "" && row.State == "gaps" {
				continue
			}
			m, e := archive.Open(rec.Manifest)
			if e != nil {
				c.Status(409)
				return
			}
			if sealedManifest(m) {
				refuse(c)
				return
			}
			hashes = append(hashes, rec.Manifest)
			for _, part := range m.Parts {
				bars, e := archive.Read(part)
				if e != nil {
					c.Status(409)
					return
				}
				for _, p := range bars {
					if sealed(p.Date, p.Date) {
						refuse(c)
						return
					}
					k := p.Market + "/" + p.Symbol
					if expected[k] || k == spec.Benchmark {
						r := ranges[k]
						if r[0] == "" || p.Date < r[0] {
							r[0] = p.Date
						}
						r[1] = max(r[1], p.Date)
						ranges[k] = r
						if m.Corporate != nil && m.Corporate.AsOf >= corporate[k].AsOf {
							corporate[k] = *m.Corporate
						}
					}
					if k == spec.Benchmark {
						if _, found := bmk[p.Date]; found {
							c.JSON(409, gin.H{"error": "基準日期重複"})
							return
						}
						bmk[p.Date] = p.Close
						if p.Basis != "raw" {
							vintages[p.Date] = time.UnixMilli(m.RetrievedMS).UTC().Format(time.DateOnly)
						}
					}
					if !expected[k] {
						continue
					}
					members[k] = k
					if first == "" || first > p.Date {
						first = p.Date
					}
					if last < p.Date {
						last = p.Date
					}
				}
			}
		}
	}
	if len(members) != len(expected) || spec.Benchmark != "" && len(bmk) == 0 {
		var missing []string
		for _, k := range spec.Symbols {
			if members[k] == "" {
				missing = append(missing, k)
			}
		}
		if spec.Benchmark != "" && len(bmk) == 0 {
			missing = append(missing, spec.Benchmark)
		}
		c.JSON(422, gin.H{"error": fmt.Sprintf("缺少 %d 個指定標的或基準，請補齊行情。%v", len(missing), missing[:min(5, len(missing))]), "missing": missing})
		return
	}
	// Daily batches and archives predating action snapshots are enriched only for selected symbols.
	var keys []string
	for k := range ranges {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		r := ranges[k]
		a := corporate[k]
		if a.Source != "" && a.First <= r[0] && a.Last >= r[1] && (!strings.HasPrefix(k, "TW/") || a.Audit != "" && a.Revision == feed.ActionRevision && len(a.Pending) == 0) {
			continue
		}
		if c.Request.Context().Err() != nil {
			return
		}
		if snap, err := feed.ActionsThrough(c.Request.Context(), k, r[0], r[1], actionTime(r[1])); err == nil {
			corporate[k] = snap
		}
	}
	// Preview is in the benchmark currency. The engine independently rebuilds
	// from frozen raw quotes, manual overrides and account FX, never from this preview.
	var dates []string
	for d := range bmk {
		dates = append(dates, d)
	}
	sort.Strings(dates)
	prev := ""
	scale := 1.
	a := corporate[spec.Benchmark]
	for _, d := range dates {
		if missing := a.MissingRatio(prev, d); missing != "" {
			c.JSON(422, gin.H{"error": spec.Benchmark + " " + missing + " 配股比例未完成，請補抓明細後重新帶入", "pending": a.Pending})
			return
		}
		split, div, mul := a.At(prev, d, vintages[d])
		px := bmk[d] * mul
		if split > 0 {
			scale *= split
		}
		scale *= 1 + div/px
		bmk[d] = px * scale
		prev = d
	}
	c.JSON(200, gin.H{"Corporate": corporate, "ReferenceKey": spec.Benchmark, "Manifests": hashes, "Members": members, "Benchmark": bmk, "Start": first, "End": last})
}

func (q *universeQueue) summary(c *gin.Context) {
	r := getUniverse(c)
	rows, e := q.db.Model(&store.UniverseResult{}).Select("state,step,summary").Where("run_id = ?", r.ID).Order("step").Rows()
	if e != nil {
		c.Status(500)
		return
	}
	defer rows.Close()
	states := map[string]int{}
	n := 0
	sum := 0.
	best := 0.
	winner := -1
	var top json.RawMessage
	type periodStats struct {
		N, Positive           int
		Mean, Worst, Drawdown float64
	}
	var segments segmentTotals
	var reverse reverseSummary
	var structure structures.Digest
	members := map[string]int{}
	stats := map[int]*periodStats{}
	picks := map[int]int{}
	for rows.Next() {
		var step int
		var state string
		var b []byte
		if rows.Scan(&state, &step, &b) != nil {
			c.Status(500)
			return
		}
		states[state]++
		if r.Kind == "structure" {
			if step == 0 && (json.Unmarshal(b, &structure) != nil || !structures.Cover(structure.Coverage) || structure.Rules+1 != r.Total) {
				c.Status(409)
				return
			}
			continue
		}
		if r.Kind == "reverse" {
			if step == 0 && (json.Unmarshal(b, &reverse) != nil || reverse.Coverage == nil) {
				c.Status(409)
				return
			}
			continue
		}
		if r.Kind == "segments" {
			var x segmentSummary
			if json.Unmarshal(b, &x) != nil || x.Symbol == "" {
				c.Status(409)
				return
			}
			if _, dupe := members[x.Symbol]; dupe {
				c.Status(409)
				return
			}
			members[x.Symbol] = step
			segments.add(x)
			continue
		}
		if r.Kind == "method" && state == "valid" {
			var result struct {
				Window methodWindow
				Test   studySummary
				Index  int
			}
			if json.Unmarshal(b, &result) != nil || result.Test.Performance == nil {
				c.Status(409)
				return
			}
			p := result.Test.Performance
			first, _ := time.Parse(time.DateOnly, result.Window.TrainStart)
			last, _ := time.Parse(time.DateOnly, result.Window.TrainEnd)
			days := int(last.Sub(first).Hours()/24) + 1
			picks[result.Index]++
			for _, k := range []int{0, days} {
				if stats[k] == nil {
					stats[k] = &periodStats{Worst: p.Excess}
				}
				x := stats[k]
				x.N++
				x.Mean += (p.Excess - x.Mean) / float64(x.N)
				x.Worst = min(x.Worst, p.Excess)
				x.Drawdown = min(x.Drawdown, p.Drawdown)
				if p.Excess > 0 {
					x.Positive++
				}
			}
		}
		var m studySummary
		if state == "valid" && json.Unmarshal(b, &m) == nil && m.Score != nil {
			if n == 0 || *m.Score > best {
				best = *m.Score
				winner = step
				top = append(json.RawMessage{}, b...)
			}
			sum += *m.Score
			n++
		}
	}
	if rows.Err() != nil {
		c.Status(500)
		return
	}
	info := gin.H{"run": r, "states": states, "remaining": r.Total - r.Done, "url": fmt.Sprintf("/universe?tab=records&run=%d", r.ID)}
	if r.Kind == "segments" {
		info["segments"] = segments
		if c.Query("members") == "1" {
			info["members"] = members
		}
	}
	if r.Kind == "structure" && structure.Rules > 0 {
		info["structure"] = structure
	}
	if r.Kind == "reverse" && reverse.Coverage != nil {
		info["reverse"] = reverse.Coverage
	}
	if len(stats) > 0 {
		info["windows"] = stats
		info["selections"] = picks
	}
	if r.Kind == "product" || r.Kind == "replay" {
		var src struct {
			Run       uint
			Candidate int
		}
		if json.Unmarshal(r.Input, &src) == nil {
			info["source"] = src
		}
	}
	if n > 0 {
		info["mean_score"] = sum / float64(n)
		info["scored"] = n
		info["candidate"] = winner
		info["best"] = top
	}
	c.JSON(200, info)
}

func refillAction(c *gin.Context) {
	var req struct{ Source, Symbol, Date string }
	if c.ShouldBindJSON(&req) != nil {
		c.JSON(400, gin.H{"error": "請指定報表、代號及官方日期"})
		return
	}
	if sealed(req.Date, req.Date) {
		refuse(c)
		return
	}
	d, err := feed.Refill(c.Request.Context(), req.Source, req.Symbol, req.Date)
	if err != nil {
		c.JSON(422, gin.H{"status": "未完成", "error": err.Error()})
		return
	}
	c.JSON(200, gin.H{"status": "已核對", "event": d})
}

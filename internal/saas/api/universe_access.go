package api

import (
	"encoding/json"
	"fmt"
	"github.com/gin-gonic/gin"
	"net/url"
	train "quantsaas/internal/saas/contesttrain"
	"quantsaas/internal/saas/store"
	"reflect"
	"sort"
	"strconv"
)

type estimateView struct {
	store.UniverseRun
	Space                                         int
	Method, Role, Start, End, Currency, Benchmark string
	Symbols, Versions                             int
	Seed                                          uint64
	Changed                                       []string
	URL                                           string
}

func describeEstimate(r store.UniverseRun, t universeTask, base map[string]json.RawMessage) estimateView {
	v := estimateView{UniverseRun: r, Space: r.Total, URL: fmt.Sprintf("/universe?tab=records&run=%d", r.ID)}
	var fields map[string]json.RawMessage
	json.Unmarshal(r.Input, &fields)
	for k, b := range fields {
		var prev, next any
		json.Unmarshal(base[k], &prev)
		json.Unmarshal(b, &next)
		if _, present := base[k]; !present || !reflect.DeepEqual(prev, next) {
			v.Changed = append(v.Changed, k)
		}
	}
	sort.Strings(v.Changed)
	describe := func(s universeSpec) {
		ids := map[string]bool{}
		for key, id := range s.Members {
			if _, ok := s.History[key]; !ok && id != "" {
				ids[id] = true
			}
		}
		for _, spans := range s.History {
			for _, v := range spans {
				if v.First <= s.End && v.Published <= s.End && (v.Last == "" || v.Last >= s.Start && v.Last >= v.Published) {
					ids[v.ID] = true
				}
			}
		}
		for _, id := range s.Excluded {
			delete(ids, id)
		}
		v.Currency, v.Benchmark, v.Symbols, v.Versions, v.Seed = s.BaseCurrency, s.Trial.Plan.Benchmark, len(ids), len(s.Manifests), s.Search.Seed
	}
	switch task := t.(type) {
	case *structureTask:
		v.Space, v.Method, v.Role, v.Start, v.End = task.library.Source.Tests, "full", "train", task.library.Source.From, task.library.Source.To
		v.Symbols, v.Versions, v.Currency = task.library.Source.Stocks, 1, "TWD"
	case *reverseTask:
		v.Space, v.Method, v.Role, v.Start, v.End = task.coverage.Parameters, "full", "train", train.Start, train.End
		v.Symbols, v.Versions, v.Currency = task.coverage.Stocks, 1, "TWD"
	case *segmentTask:
		v.Method, v.Role, v.Start, v.End = "full", "train", train.Start, train.End
		v.Symbols, v.Versions, v.Currency = task.Count(), 1, "TWD"
	case *studyTask:
		s := task.spec
		v.Space, v.Method, v.Role, v.Start, v.End = task.explorer.Space, s.Search.Method, s.Role, s.Start, s.End
		describe(s)
	case *universeMethod:
		s := task.original
		for i, w := range task.request.Windows {
			if i == 0 || w.TrainStart < s.Start {
				s.Start = w.TrainStart
			}
			if i == 0 || w.TestEnd > s.End {
				s.End = w.TestEnd
			}
		}
		describe(s)
		v.Start, v.End = s.Start, s.End
		v.Method = task.request.Selection
	case universeReplay:
		describe(task.study.spec)
		v.Method = "replay"
		v.Role = task.study.spec.Role
		v.Start = task.study.spec.Start
		v.End = task.study.spec.End
	}
	return v
}
func (q *universeQueue) trace(c *gin.Context) {
	r := getUniverse(c)
	step, e := strconv.Atoi(c.Param("step"))
	from, e2 := strconv.Atoi(c.DefaultQuery("from", "0"))
	limit, e3 := strconv.Atoi(c.DefaultQuery("limit", "10"))
	if e != nil || e2 != nil || e3 != nil || step < 0 || step >= r.Done || from < 0 || limit < 1 || limit > 200 {
		c.Status(400)
		return
	}
	var item store.UniverseResult
	if q.db.Where("run_id=? AND step=?", r.ID, step).First(&item).Error != nil {
		c.Status(404)
		return
	}
	if r.Kind == "segments" {
		segmentTrace(c, r, item, from, limit)
		return
	}
	var list []json.RawMessage
	if len(item.Detail) > 0 && json.Unmarshal(item.Detail, &list) != nil {
		if !json.Valid(item.Detail) {
			c.Status(409)
			return
		}
		list = []json.RawMessage{json.RawMessage(item.Detail)}
	}
	rows := []json.RawMessage{}
	count := 0
	link := fmt.Sprintf("/universe?tab=records&run=%d&step=%d", r.ID, step)
	symbol, date := c.Query("symbol"), c.Query("date")
	for _, raw := range list {
		if symbol != "" || date != "" {
			var meta struct {
				Symbol, Day, Date string
				Marks             map[string]float64
				Orders            []struct{ Symbol string }
			}
			if json.Unmarshal(raw, &meta) != nil {
				c.Status(409)
				return
			}
			if date != "" && date != meta.Day && date != meta.Date {
				continue
			}
			if symbol != "" && date != "" {
				if meta.Symbol == symbol {
					link += "#" + url.PathEscape(symbol) + "%40" + date
				} else if _, found := meta.Marks[symbol]; found {
					link += "#" + url.Values{"date": {date}, "symbol": {symbol}, "view": {"持股演變"}}.Encode()
				}
			}
			if symbol != "" && symbol != meta.Symbol {
				if _, ok := meta.Marks[symbol]; !ok {
					continue
				}
				var obj map[string]json.RawMessage
				json.Unmarshal(raw, &obj)
				for _, k := range []string{"Held", "Goal", "Marks", "Income", "Pending", "Actions", "Reasons"} {
					if data, ok := obj[k]; ok {
						var m map[string]json.RawMessage
						if json.Unmarshal(data, &m) == nil {
							obj[k], _ = json.Marshal(m[symbol])
						}
					}
				}
				var signals map[string]map[string]float64
				if json.Unmarshal(obj["Signals"], &signals) == nil {
					view := map[string]float64{}
					for k, v := range signals {
						if x, ok := v[symbol]; ok {
							view[k] = x
						}
					}
					obj["Signals"], _ = json.Marshal(view)
				}
				var orders []json.RawMessage
				json.Unmarshal(obj["Orders"], &orders)
				filtered := []json.RawMessage{}
				for i, o := range meta.Orders {
					if o.Symbol == symbol {
						filtered = append(filtered, orders[i])
					}
				}
				obj["Orders"], _ = json.Marshal(filtered)
				var ids []string
				json.Unmarshal(obj["Eligible"], &ids)
				yes := false
				for _, id := range ids {
					if id == symbol {
						yes = true
					}
				}
				obj["Eligible"], _ = json.Marshal(yes)
				obj["Symbol"], _ = json.Marshal(symbol)
				raw, _ = json.Marshal(obj)
			}
		}
		if count >= from && len(rows) < limit {
			rows = append(rows, raw)
		}
		count++
	}
	c.JSON(200, gin.H{"run": r.ID, "candidate": step, "total": count, "from": from, "rows": rows, "url": link})
}

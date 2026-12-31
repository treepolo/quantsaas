// Local, bounded worker for the training-only structure study. The task and
// owner are authenticated before opening the fixed #2 archive. No database I/O.
package main

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	t "quantsaas/internal/saas/contesttrain"
	r "quantsaas/internal/saas/reversal"
	s "quantsaas/internal/saas/structures"
	"slices"
	"sort"
	"strconv"
	"time"
)

func must(err error) {
	if err != nil {
		panic(err)
	}
}
func assert(ok bool, why string) {
	if !ok {
		panic(why)
	}
}
func path(f string) string { return filepath.Join(s.Dir, f) }
func writeNew(dst string, content []byte) {
	if b, e := os.ReadFile(dst); e == nil {
		assert(slices.Equal(b, content), "refusing to overwrite "+filepath.Base(dst))
		return
	} else if !os.IsNotExist(e) {
		must(e)
	}
	f, e := os.OpenFile(dst+".partial", os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	must(e)
	_, e = f.Write(content)
	must(e)
	must(f.Sync())
	must(f.Close())
	must(os.Rename(dst+".partial", dst))
}
func jsonBytes(x any) []byte  { b, e := json.Marshal(x); must(e); return b }
func save(file string, v any) { writeNew(path(file), jsonBytes(v)) }
func read(file string, v any) { b, e := os.ReadFile(path(file)); must(e); must(json.Unmarshal(b, v)) }

var client = &http.Client{Transport: &http.Transport{}, Timeout: 45 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}

func official(q string, dst any) {
	token := os.Getenv("QUANTSAAS_API_TOKEN")
	assert(token != "", "local authorization required")
	req, e := http.NewRequest("GET", "http://127.0.0.1:8080/api/v1/lab/universe/"+q, nil)
	must(e)
	req.Header.Set("Authorization", "Bearer "+token)
	res, e := client.Do(req)
	must(e)
	defer res.Body.Close()
	assert(res.StatusCode == 200, fmt.Sprintf("official API %s HTTP %d", q, res.StatusCode))
	must(json.NewDecoder(io.LimitReader(res.Body, 16<<20)).Decode(dst))
}

type origin struct {
	idx    r.Index
	quotes t.Index
	view   r.View
}

func verified() *origin {
	var cap struct {
		Tasks, Accounting []string
		Version           string
	}
	official("capabilities", &cap)
	assert(cap.Version == "universe-6" && slices.Contains(cap.Tasks, "reverse") && slices.Contains(cap.Accounting, "holdout_from_2021"), "service or lock")
	var m struct {
		Run struct {
			Status, Kind, Digest, Version string
			Done, Total                   int
		}
		Reverse r.Coverage
		Input   struct{ Source string }
	}
	official("runs/1?input=1", &m)
	assert(m.Run.Kind == "segments" && m.Run.Status == "completed" && m.Run.Digest == r.Digest && m.Run.Total == r.Stocks && m.Run.Done == r.Stocks && m.Input.Source == r.Source, "invalid #1")
	official("runs/2/summary", &m)
	assert(m.Run.Kind == "reverse" && m.Run.Status == "completed" && m.Run.Digest == s.Origin && m.Run.Done == 39 && m.Run.Total == 39 && s.Verified(m.Reverse), "invalid #2")
	files, e := r.Mount(r.Dir, s.Archive)
	must(e)
	a := &origin{view: r.View{Root: r.Dir, Catalog: files}}
	a.idx, e = a.view.Index()
	must(e)
	a.quotes, e = t.Open(t.Root, t.ArchiveOwner, r.Source)
	must(e)
	assert(slices.Equal(a.idx.Calendar, a.quotes.Calendar) && len(a.quotes.Members) == r.Stocks, "calendar")
	for j, m := range a.idx.Members {
		assert(m.Symbol == a.quotes.Members[j].Symbol, "ticker mismatch")
	}
	return a
}
func (o *origin) turns(id int, b []r.Bar) []s.Span {
	m := o.idx.Members[id]
	cal := o.idx.Calendar
	loc := func(d string, role uint8) int {
		at := sort.SearchStrings(cal, d)
		j := sort.Search(len(b), func(k int) bool { return int(b[k].Time) >= at })
		assert(at >= r.Warm && at < len(cal) && cal[at] == d && j < len(b) && int(b[j].Time) == at && b[j].Role&role != 0, "turn")
		return j
	}
	var out []s.Span
	for {
		var page struct {
			Symbol, Source string
			Total, From    int
			Rows           []struct {
				Start, Peak    struct{ Date string }
				Group, Missing int
			}
		}
		official(fmt.Sprintf("runs/1/trace/%d?view=rallies&from=%d&limit=200", id, len(out)), &page)
		assert(page.Symbol == m.Symbol && page.Source == r.Source && page.From == len(out), "source")
		for _, x := range page.Rows {
			a, z := loc(x.Start.Date, 1), loc(x.Peak.Date, 2)
			assert(a < z && int(b[z].Time-b[a].Time)-(z-a) == x.Missing, "gaps")
			out = append(out, s.Span{Start: a, Peak: z, Group: x.Group, Missing: x.Missing})
		}
		if len(out) == page.Total {
			return out
		}
		assert(len(page.Rows) > 0 && len(out) < page.Total, "paging")
	}
}
func (o *origin) source(limit int) {
	data := s.Source{Parent: s.Origin, Archive: s.Archive}
	count, groups, gaps, obs := 0, 0, 0, 0
	for j, m := range o.idx.Members[:limit] {
		b, e := o.view.Series(m)
		must(e)
		x := o.turns(j, b)
		unique := map[int]bool{}
		for _, v := range x {
			unique[v.Group] = true
			if v.Missing > 0 {
				gaps++
			}
		}
		data.Turns = append(data.Turns, x)
		count += len(x)
		groups += len(unique)
		obs += m.Count - m.Start
	}
	if limit == r.Stocks {
		assert(count == 27992 && groups == 5714 && gaps == 2662 && obs == r.Quoted, "training coverage")
		var cp r.Checkpoint
		must(o.view.JSON("profiles.json", &cp))
		must(cp.Check())
		var ct r.Counts
		must(o.view.JSON("counts.json", &ct))
		must(ct.Check(&cp))
		for j := 0; j < r.Families; j++ {
			var v struct {
				Profile    r.ProfileGroup
				Statistics r.Group
			}
			official(fmt.Sprintf("runs/2/reverse?view=family&family=%d", j), &v)
			assert(slices.Equal(jsonBytes(v.Profile), jsonBytes(cp.Groups[j])) && slices.Equal(jsonBytes(v.Statistics), jsonBytes(ct.Groups[j])), "family proof")
		}
		var rows struct{ Rows []struct{ Detail []r.Scale } }
		official("runs/2/results?detail=1&offset=37&limit=1", &rows)
		assert(len(rows.Rows) == 1 && len(rows.Rows[0].Detail) == 239, "scale rows")
		var windows []r.PauseTable
		official("runs/2/reverse?view=stalls", &windows)
		assert(len(windows) == 63, "stalls")
		save("scales.json", rows.Rows[0].Detail)
		save("pauses.json", windows)
		save("source.json", data)
	}
	fmt.Printf("source stocks=%d bars=%d spans=%d groups=%d gaps=%d sha=%s\n", limit, obs, count, groups, gaps, r.Hash(jsonBytes(data)))
}
func main() {
	defer protect()()
	assert(len(os.Args) > 1, "missing study action")
	must(os.MkdirAll(s.Dir, 0700))
	argv := os.Args[1:]
	o := verified()
	switch argv[0] {
	case "check", "pilot-batch", "batch":
		assert(len(argv) > 1, "batch code required")
		for _, v := range argv[1:] {
			o.study(v, map[string]int{"check": 0, "pilot-batch": 13, "batch": r.Stocks}[argv[0]])
		}
	case "matrix-pilot", "matrix":
		assert(len(argv) == 4, "matrix name, first and end (exclusive)")
		first, e := strconv.Atoi(argv[2])
		must(e)
		end, e := strconv.Atoi(argv[3])
		must(e)
		study := loadMatrix(argv[1])
		assert(first >= 0 && end > first && end <= len(study.terms), "matrix range")
		assert(study.Target == "" || (end == first+1 && study.enabled(first)), "matrix target")
		size := r.Stocks
		if argv[0] == "matrix-pilot" {
			size = 13
		}
		for then := first; then < end; then++ {
			for from := 0; from < len(study.terms); from += study.Width {
				b := study.batch(then, from)
				o.evaluate(b, size, false)
			}
		}
	case "catalog":
		assert(len(argv) == 2, "one local archive")
		catalog(argv[1])
	case "precision", "precision-pilot":
		assert(len(argv) > 1, "calendar timing references")
		size := r.Stocks
		if argv[0] == "precision-pilot" {
			size = 13
		}
		o.timingControls(size, argv[1:])
	case "events", "events-pilot":
		assert(len(argv) > 1, "episode labels")
		size := r.Stocks
		if argv[0] == "events-pilot" {
			size = 13
		}
		o.events(size, argv[1:])
	case "duel", "duel-pilot":
		assert(len(argv) == 2, "contrast name")
		size := r.Stocks
		if argv[0] == "duel-pilot" {
			size = 13
		}
		o.duels(argv[1], size)
	case "paths", "paths-pilot":
		size := r.Stocks
		if argv[0] == "paths-pilot" {
			size = 13
		}
		o.forward(argv[1:], size)
	case "match":
		assert(len(argv) > 1, "missing studies")
		o.match(argv[1:])
	case "overlap":
		overlap(argv[1], argv[2:])
	case "pilot":
		o.source(4)
	case "contrast-pilot":
		o.contrast(12)
	case "contrast":
		o.contrast(r.Stocks)
	case "net-pilot":
		o.network(60, 1, 39)
	case "networks":
		o.networks()
	case "panel-pilot":
		o.panel(20, 12)
	case "panel":
		for _, n := range s.Periods {
			o.panel(n, r.Stocks)
		}
	case "source":
		o.source(r.Stocks)
	default:
		panic("unknown action")
	}
}

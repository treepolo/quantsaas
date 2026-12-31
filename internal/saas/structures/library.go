package structures

import (
	"bytes"
	"encoding/json"
	"io"
	"math"
	"os"
	"path/filepath"
	r "quantsaas/internal/saas/reversal"
	u "quantsaas/internal/universe/structure"
	"slices"
	"strings"
	"time"
)

// The formal job takes only the digest of a local read-only library. Hashes
// bind the definitions, matched controls, diagnostics and public coverage.
// Neither prices nor result files can be selected through an API path.
type Reference struct{ ID, Hash string }
type Digest struct {
	Coverage
	Run, Periods, Rounds, Pairs, Directions, Ancillary int
	Basis, ArchiveID, Evidence                         string
}
type Library struct {
	Source Digest
	Rules  []Reference
}
type Finding struct{ Section, Title, Observation, Evidence string }
type Article struct {
	Title    string
	Findings []Finding
	Lineage  []Meta
}
type Projection struct {
	Value                                                             int
	Signals, Conflicts, Entries, Closed, Held, Unclear, Days, Matched int
	PnL, Up, Down, Group                                              float64
}
type Axis struct {
	Additional                          int
	Name, Parameter, Unit, Method, Hash string
	Points                              []Projection
}
type Sheet struct {
	Label string
	Notes []Finding
	Item  Item
	Pair  []Overlap
	Match Timing
	Axes  []Axis
}
type Header struct {
	Batch, Family, Name, ID                                                  string
	Signals, Conflicts, Entries, Trades, Years, Matched, Groups, Both, Tests int
	Mean, Time, Group, Up, Down                                              float64
}

func Fraction(v float64, n int) float64 {
	if n > 0 {
		return v / float64(n)
	}
	return 0
}
func (d Sheet) Head() Header {
	z, x, m := d.Item.Rule, d.Item.Result, d.Match.Joint
	b, q, c := x.Total.Trades, x.Total.Observations, x.Catch
	tests := len(d.Item.Nearby) + 1
	for _, axis := range d.Axes {
		tests += axis.Additional
	}
	return Header{Batch: d.Label, Family: z.Family, Name: z.Name, ID: z.ID, Signals: q.Detections, Conflicts: q.Conflict, Entries: q.Starts, Trades: b.Closed, Years: x.YearWins, Matched: m.N, Groups: c.GroupsTouched, Both: c.NearBoth, Tests: tests, Mean: Fraction(b.Return, b.Closed), Time: Fraction(float64(b.Days), q.Eligible), Group: c.EqualGroups, Up: Fraction(float64(m.Observed[0])-m.Expected[0], m.N), Down: Fraction(float64(m.Observed[1])-m.Expected[1], m.N)}
}
func content(code string, dst any) error {
	if !r.ManifestID(code) {
		return Err
	}
	fp := filepath.Join(Dir, "library", code+".json")
	info, e := os.Lstat(fp)
	if e != nil || !info.Mode().IsRegular() || info.Size() <= 0 || info.Size() > 8<<20 {
		return Err
	}
	file, e := os.Open(fp)
	if e != nil {
		return Err
	}
	defer file.Close()
	b, e := io.ReadAll(io.LimitReader(file, 8<<20+1))
	if e != nil || int64(len(b)) != info.Size() || r.Hash(b) != code {
		return Err
	}
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.DisallowUnknownFields()
	if dec.Decode(dst) != nil || dec.Decode(new(any)) != io.EOF {
		return Err
	}
	return nil
}
func Cover(c Coverage) bool {
	return c.From == Epoch && c.To == End && c.Origin == Origin && c.Archive == Archive && c.Edition == Version && c.Stocks == r.Stocks && c.Quotes == r.Quoted && c.Spans == 27992 && c.Groups == 5714 && c.Rules > 0 && c.Tests >= c.Rules
}
func (l Library) Check() error {
	m := l.Source
	n := len(l.Rules)
	if !Cover(m.Coverage) || m.Run != 2 || m.Rules != n || m.Pairs != n*(n-1)/2 || m.Periods != 239 || m.Rounds <= 0 || m.Directions <= 0 || m.Ancillary < 0 || !r.ManifestID(m.Basis) || !r.ManifestID(m.Evidence) || m.ArchiveID != "" {
		return Err
	}
	seen := map[string]bool{}
	for _, v := range l.Rules {
		if !Code.MatchString(v.ID) || seen[v.ID] || !r.ManifestID(v.Hash) {
			return Err
		}
		seen[v.ID] = true
	}
	return nil
}
func Open(id string) (*Library, *Article, error) {
	var l Library
	if content(id, &l) != nil || l.Check() != nil {
		return nil, nil, Err
	}
	var a Article
	if content(l.Source.Basis, &a) != nil || len(a.Lineage) == 0 || strings.TrimSpace(a.Title) == "" || len(a.Findings) == 0 {
		return nil, nil, Err
	}
	seen := map[string]bool{}
	n := 0
	for _, h := range a.Lineage {
		if !Cover(h.Coverage) || !Code.MatchString(h.Round) || seen[h.Round] {
			return nil, nil, Err
		}
		n += h.Coverage.Rules
		seen[h.Round] = true
	}
	if n != len(l.Rules) {
		return nil, nil, Err
	}
	l.Source.ArchiveID = id
	return &l, &a, nil
}
func (l Library) Load(index int) (Sheet, error) {
	var d Sheet
	if index < 0 || index >= len(l.Rules) || content(l.Rules[index].Hash, &d) != nil || l.ValidPage(index, &d) != nil {
		return Sheet{}, Err
	}
	return d, nil
}
func trainingDate(v string) bool {
	_, e := time.Parse(time.DateOnly, v)
	return e == nil && v >= Epoch && v <= End
}
func (v Result) check(symbol string) bool {
	q, b, c := v.Total.Observations, v.Total.Trades, v.Catch
	if v.ID != symbol || v.Stocks != r.Stocks || q.Eligible != r.Quoted || q.Full.Total() > q.Starts || q.Starts > q.Detections || q.Detections > r.Quoted || b.Closed+b.Open != b.Buys || c.Spans != 27992 || c.Groups != 5714 || c.Participated+c.Missed != c.Observed || c.Observed > c.Spans || c.NearBoth > min(c.NearEntry, c.NearExit) || c.GroupsTouched > c.GroupsSeen || c.GroupsSeen > c.Groups {
		return false
	}
	n, tr := 0, 0
	for _, x := range v.Years {
		n += x.Observations.Eligible
		tr += x.Trades.Closed
	}
	if n != r.Quoted || tr != b.Closed {
		return false
	}
	for _, samples := range [][]Sample{v.Best, v.Worst} {
		for _, a := range samples {
			if !trainingDate(a.In) || !trainingDate(a.Out) || !trainingDate(a.End) || !trainingDate(a.Signal) || a.Signal >= a.In || a.In > a.End || a.End >= a.Out {
				return false
			}
		}
	}
	for _, hits := range [][]Hit{v.Precise, v.Miss} {
		for _, a := range hits {
			if !trainingDate(a.Start) || !trainingDate(a.Peak) || a.Start >= a.Peak || a.Entry != "" && !trainingDate(a.Entry) || a.Exit != "" && !trainingDate(a.Exit) {
				return false
			}
		}
	}
	return true
}
func (l Library) ValidPage(index int, d *Sheet) error {
	if index < 0 || index >= len(l.Rules) || d == nil {
		return Err
	}
	id := l.Rules[index].ID
	item, m := &d.Item, &d.Match
	a := item.Result
	if item.Rule.ID != id || !Code.MatchString(d.Label) || !a.check(id) || len(item.Rule.Variants) != len(item.Nearby) || len(d.Notes) == 0 || m.ID != id || m.Distribution != a.Total.Observations.Full || m.Full != m.Distribution.Total() {
		return Err
	}
	m0 := []Delta{m.Broad, m.Joint, m.Context}
	for j, unknown := range []int{0, m.UnknownRisk, m.UnknownBreakout} {
		z := m0[j]
		if z.N+z.NoControl+unknown != m.Full || z.Observed.Total() != z.N || z.N < 0 || z.NoControl < 0 || unknown < 0 || z.Dates > z.N || z.N > 0 && z.Blocks+z.Lost != 2048 {
			return Err
		}
	}
	spec := Batch{d.Label, "library", "2", "verified", []u.Rule{item.Rule}}
	_, rules, _, e := spec.Prepare()
	if e != nil {
		return Err
	}
	if _, e = u.Compile(rules, Fields()); e != nil {
		return Err
	}
	for j, z := range item.Nearby {
		if !z.check(id) || z.Setting != item.Rule.Variants[j].Name {
			return Err
		}
	}
	for _, axis := range d.Axes {
		if !r.ManifestID(axis.Hash) || axis.Name == "" || len(axis.Points) == 0 || axis.Additional < 0 || axis.Additional > len(axis.Points) {
			return Err
		}
		last := -1
		for _, v := range axis.Points {
			if v.Value <= last || math.IsNaN(v.PnL) || v.Matched < 0 || v.Matched > v.Entries {
				return Err
			}
			last = v.Value
		}
	}
	if len(d.Pair) != len(l.Rules)-1 {
		return Err
	}
	seen := map[string]bool{id: true}
	for _, p := range d.Pair {
		if p.A != id || seen[p.B] || p.Known != p.Neither+p.ActiveA+p.ActiveB-p.Both || p.AOnly+p.Common != a.Catch.GroupsTouched {
			return Err
		}
		seen[p.B] = true
	}
	if slices.ContainsFunc(l.Rules, func(v Reference) bool { return !seen[v.ID] }) {
		return Err
	}
	return nil
}

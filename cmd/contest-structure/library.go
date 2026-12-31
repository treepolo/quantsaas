package main

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	r "quantsaas/internal/saas/reversal"
	s "quantsaas/internal/saas/structures"
)

// A label resolves only to a file already produced by this training worker.
// Rule content (including empirical judgements) stays on the owner's machine.
type delivery struct {
	Title, Overlap     string
	Labels, Directions []string
	Rounds             int
	Findings           []s.Finding
	Judgements         map[string][]s.Finding
	Studies            map[string][]scaleRef
	Extra              []string
	Matrices           []string
}
type scaleRef struct{ Code, Parameter, Name, Unit, Method string }

func libraryStore(v any) string {
	data := jsonBytes(v)
	h := r.Hash(data)
	writeNew(path(filepath.Join("library", h+".json")), data)
	return h
}
func projection(value int, v s.Result) s.Projection {
	t := v.Total.Trades
	o := v.Total.Observations
	z := o.Peers
	// Different from a matched non-target control. This is the comparison with
	// every other complete observation in the same date/volatility/strength bin.
	return s.Projection{Value: value, Signals: o.Detections, Conflicts: o.Conflict, Entries: o.Starts, Closed: t.Closed, Held: t.Open, Unclear: o.Unknown, Days: t.Days, Matched: z.Matched, PnL: s.Fraction(t.Return, t.Closed), Up: s.Fraction(float64(z.Hits[0])-z.Base[0], z.Matched), Down: s.Fraction(float64(z.Hits[1])-z.Base[1], z.Matched), Group: v.Catch.EqualGroups}
}
func (z scaleRef) curve(v s.Item) (s.Axis, int) {
	assert(s.Code.MatchString(z.Code), "invalid sweep code")
	var b s.Batch
	read("batch-"+z.Code+".json", &b)
	var x s.Partition
	read("result-"+z.Code+".json", &x)
	assert(b.Round == z.Code && x.SourceHash == r.Hash(jsonBytes(b)) && s.Cover(x.Metadata.Coverage) && len(x.Items) == 1 && x.Items[0].Rule.ID == v.Rule.ID, "scale source")
	data := x.Items[0]
	key := z.Parameter
	assert(bytes.Equal(jsonBytes(data.Result), jsonBytes(v.Result)), "different anchor")
	a := s.Axis{Name: z.Name, Parameter: key, Method: z.Method, Unit: z.Unit, Hash: r.Hash(jsonBytes(x))}
	values := map[int]bool{}
	add := func(val float64, g s.Result) {
		n := int(val)
		assert(float64(n) == val && n >= 2 && n <= 240 && !values[n] && g.Stocks == r.Stocks && g.Catch.Groups == 5714 && g.Total.Observations.Eligible == r.Quoted, "settings or coverage")
		values[n] = true
		a.Points = append(a.Points, projection(n, g))
	}
	add(v.Rule.Params[key], v.Result)
	for _, item := range []*s.Item{&v, &data} {
		assert(len(item.Nearby) == len(item.Rule.Variants), "bad variants")
		for j, q := range item.Nearby {
			setting := item.Rule.Variants[j]
			assert(q.Setting == setting.Name && q.ID == v.Rule.ID, "scale setting")
			if n, ok := setting.Set[key]; ok && len(setting.Set) == 1 {
				add(n, q)
			} else {
				assert(item == &v, "not single axis")
			}
		}
	}
	assert(len(a.Points) == 239, "missing scale")
	slices.SortFunc(a.Points, func(a, b s.Projection) int { return a.Value - b.Value })
	return a, len(data.Nearby)
}
func orient(x s.Overlap, code string) s.Overlap {
	if x.A == code {
		return x
	}
	assert(x.B == code, "pair id")
	x.A, x.B = x.B, x.A
	x.AOnly, x.BOnly = x.BOnly, x.AOnly
	x.FlipAB, x.FlipBA = x.FlipBA, x.FlipAB
	x.ActiveA, x.ActiveB = x.ActiveB, x.ActiveA
	return x
}
func roundContent(label string) s.Partition {
	var b s.Batch
	read("batch-"+label+".json", &b)
	return verifyBatch(b)
}
func verifyBatch(b s.Batch) s.Partition {
	label := b.Round
	var x s.Partition
	read("result-"+label+".json", &x)
	assert(s.Cover(x.Metadata.Coverage) && x.Metadata.Round == label && x.SourceHash == r.Hash(jsonBytes(b)) && x.Metadata.Coverage.Rules == len(x.Items), "source hash")
	count := 0
	for j, v := range x.Items {
		assert(bytes.Equal(jsonBytes(v.Rule), jsonBytes(b.Rules[j])), "source rule")
		count += 1 + len(v.Nearby)
	}
	assert(count == x.Metadata.Coverage.Tests, "parent settings")
	return x
}
func catalog(label string) {
	assert(s.Code.MatchString(label), "library ID")
	var in delivery
	read("delivery-"+label+".json", &in)
	assert(s.Code.MatchString(in.Overlap) && in.Title != "" && len(in.Findings) > 0, "delivery")
	must(os.MkdirAll(path("library"), 0700))
	refs := seriesRefs(in.Labels)
	var overlap s.Universe
	read("overlap-"+in.Overlap+".json", &overlap)
	assert(slices.Equal(in.Labels, overlap.Labels) && len(overlap.IDs) == len(refs), "overlap source")
	size := len(refs)
	assert(len(overlap.Pairs) == size*(size-1)/2, "pair total")
	lookup := map[string][]int{}
	for i, p := range overlap.Pairs {
		lookup[p.A] = append(lookup[p.A], i)
		lookup[p.B] = append(lookup[p.B], i)
	}
	l := s.Library{}
	article := s.Article{Title: in.Title, Findings: in.Findings}
	used := map[string]int{}
	proof := map[string]string{}
	for _, key := range append([]string{"source", "basis", "contrast", "scales", "pauses", "overlap-" + in.Overlap}, in.Extra...) {
		assert(s.Code.MatchString(key), "proof file")
		b, e := os.ReadFile(path(key + ".json"))
		must(e)
		proof[key] = r.Hash(b)
	}
	var n, tests, extra int
	sequenced := map[string][]s.Axis{}
	for _, key := range in.Matrices {
		m := loadMatrix(key)
		for _, v := range m.terms {
			_, exists := lookup[v.ID]
			assert(exists, "matrix parent missing")
		}
		m.merge(sequenced, proof)
	}
	for _, label := range in.Labels {
		x := roundContent(label)
		article.Lineage = append(article.Lineage, x.Metadata)
		proof["result-"+label] = r.Hash(jsonBytes(x))
		tests += x.Metadata.Coverage.Tests
		for _, item := range x.Items {
			id := item.Rule.ID
			assert(id == overlap.IDs[n] && id == refs[n].id, "catalog order")
			d := s.Sheet{Item: item, Label: label, Notes: in.Judgements[id]}
			used[item.Rule.Family]++
			read("timing-"+label+"-"+id+".json", &d.Match)
			for _, k := range lookup[id] {
				d.Pair = append(d.Pair, orient(overlap.Pairs[k], id))
			}
			for _, scale := range in.Studies[id] {
				a, k := scale.curve(item)
				a.Additional = k
				extra += k
				d.Axes = append(d.Axes, a)
			}
			for _, a := range sequenced[id] {
				d.Axes = append(d.Axes, a)
				extra += a.Additional
			}
			l.Rules = append(l.Rules, s.Reference{ID: id, Hash: libraryStore(d)})
			n++
		}
	}
	assert(n == size && len(in.Judgements) == n, "entries")
	for _, key := range in.Directions {
		assert(used[key] > 0 && strings.TrimSpace(key) != "", "missing family")
	}
	l.Source = s.Digest{Coverage: s.Coverage{From: s.Epoch, To: s.End, Origin: s.Origin, Archive: s.Archive, Edition: s.Version, Stocks: r.Stocks, Quotes: r.Quoted, Spans: 27992, Groups: 5714, Rules: n, Tests: tests + extra}, Run: 2, Directions: len(in.Directions), Rounds: in.Rounds, Pairs: len(overlap.Pairs), Periods: 239, Ancillary: extra, Basis: libraryStore(article), Evidence: libraryStore(proof)}
	for _, v := range l.Rules {
		assert(r.ManifestID(v.Hash), "digest")
	}
	must(l.Check())
	sha := libraryStore(l)
	sealed, _, e := s.Open(sha)
	must(e)
	for j := range sealed.Rules {
		_, err := sealed.Load(j)
		if err != nil {
			panic(fmt.Errorf("sheet %d: %w", j, err))
		}
	}
	save("library-"+label+".json", sealed.Source)
	fmt.Printf("training records=%d studies=%d auxiliary settings=%d relations=%d digest=%s\n", n, tests, extra, len(overlap.Pairs), sha)
}

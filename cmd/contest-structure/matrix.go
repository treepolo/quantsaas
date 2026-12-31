package main

import (
	"fmt"
	r "quantsaas/internal/saas/reversal"
	s "quantsaas/internal/saas/structures"
	u "quantsaas/internal/universe/structure"
	"regexp"
	"slices"
	"strconv"
)

// A materialized sequence always acts on the later close. Earlier conditions
// are the source formulae at their original settings, never retrospective tags,
// portfolio holdings, or the success of an earlier order.
type matrixPlan struct {
	Key, Title, Scope, Idea, Prediction, Falsifier, Leave string
	Labels, IDs                                           []string
	Horizon, Width                                        int
	Delays                                                []int
	// A single later rule can use its own exit. A blank target is the
	// shared-exit study and preserves the existing study fingerprint.
	Target string `json:",omitempty"`
}
type sequenceStudy struct {
	matrixPlan
	terms []u.Rule
}

var partToken = regexp.MustCompile("[^()[:space:]]+")

func literal(z u.Rule) string {
	return partToken.ReplaceAllStringFunc(z.Enter, func(v string) string {
		if x, ok := z.Params[v]; ok {
			return strconv.FormatFloat(x, 'g', -1, 64)
		}
		return v
	})
}
func (p matrixPlan) valid() bool {
	if !s.Code.MatchString(p.Key) || len(p.Key) > 20 || len(p.IDs) < 2 || p.Horizon < 1 || p.Horizon > 1228 || p.Width < 1 || p.Width > 64 || len(p.Delays) < 1 || p.Width*(len(p.Delays)+1) > 300 {
		return false
	}
	prev := 0
	for _, d := range p.Delays {
		if d <= prev || d > 240 {
			return false
		}
		prev = d
	}
	return p.Target == "" || slices.Contains(p.IDs, p.Target)
}
func loadMatrix(key string) sequenceStudy {
	var p matrixPlan
	assert(s.Code.MatchString(key), "study name")
	read("matrix-"+key+".json", &p)
	assert(p.Key == key && p.valid(), "sequence settings")
	all := map[string]u.Rule{}
	for _, label := range p.Labels {
		assert(s.Code.MatchString(label), "parent batch")
		for _, item := range roundContent(label).Items {
			_, dup := all[item.Rule.ID]
			assert(!dup, "repeated source")
			all[item.Rule.ID] = item.Rule
		}
	}
	m := sequenceStudy{matrixPlan: p}
	for _, id := range p.IDs {
		z, ok := all[id]
		assert(ok, "missing or repeated sequence parent")
		delete(all, id)
		m.terms = append(m.terms, z)
	}
	return m
}

func (m sequenceStudy) enabled(then int) bool {
	return m.Target == "" || m.IDs[then] == m.Target
}

func (m sequenceStudy) settings() int {
	n := len(m.IDs)
	if m.Target != "" {
		return n * (1 + len(m.Delays))
	}
	return n*n*len(m.Delays) + n*(n+1)/2
}

// Only a shared exit makes simultaneous entries interchangeable.
func (m sequenceStudy) values(then, prior int) []int {
	if m.Target != "" || prior <= then {
		return append([]int{0}, m.Delays...)
	}
	return m.Delays
}
func (m sequenceStudy) batch(then, from int) s.Batch {
	key := fmt.Sprintf("%s-b%03d-a%03d", m.Key, then, from)
	b := s.Batch{Round: key, Label: m.Title, Parent: m.Key, Notes: m.Idea}
	z := m.terms[then]
	for prior := from; prior < min(len(m.terms), from+m.Width); prior++ {
		a := m.terms[prior]
		left, right := literal(a), literal(z)
		values := m.values(then, prior)
		now := 0.
		if values[0] == 0 {
			now = 1
		}
		t := u.Rule{ID: fmt.Sprintf("ab%03d_%03d", prior, then), Name: a.Name + " → " + z.Name, Family: m.Title,
			Idea: m.Idea, Scope: m.Scope, Prediction: m.Prediction, Falsifier: m.Falsifier, Parent: a.ID + " → " + z.ID,
			Enter: fmt.Sprintf("(and (if same %s (since span %s)) %s)", left, left, right),
			Leave: m.Leave, Horizon: m.Horizon, Params: map[string]float64{"same": now, "span": float64(m.Delays[0])}}
		for _, d := range values[1:] {
			t.Variants = append(t.Variants, u.Change{Name: fmt.Sprintf("span=%d", d), Set: map[string]float64{"same": 0, "span": float64(d)}})
		}
		b.Rules = append(b.Rules, t)
	}
	return b
}
func (m sequenceStudy) merge(dst map[string][]s.Axis, proof map[string]string) {
	n := len(m.terms)
	plan := r.Hash(jsonBytes(m.matrixPlan))
	name := "matrix-" + m.Key
	_, dup := proof[name]
	assert(!dup, "matrix repeated")
	proof[name] = plan
	// Hold compact projections only. Raw panels are verified one tile at a time.
	rows := make([][]s.Axis, n)
	count := 0
	for then, t := range m.terms {
		if !m.enabled(then) {
			continue
		}
		for from := 0; from < n; from += m.Width {
			v := verifyBatch(m.batch(then, from))
			h := r.Hash(jsonBytes(v))
			proof["result-"+v.Metadata.Round] = h
			for k, it := range v.Items {
				prior := from + k
				a := m.terms[prior]
				axis := s.Axis{Name: a.ID + " · " + a.Name + " → " + t.ID, Parameter: "span", Unit: "交易日", Method: a.Name + " → " + t.Name + "。" + m.Scope, Hash: h}
				if m.Target != "" {
					axis.Name += " · 原退出"
				}
				vals := m.values(then, prior)
				assert(len(vals) == len(it.Nearby)+1, "matrix dimensions")
				for j, d := range vals {
					z := it.Result
					if j > 0 {
						z = it.Nearby[j-1]
						assert(z.Setting == it.Rule.Variants[j-1].Name, "matrix point name")
					}
					assert(z.ID == it.Rule.ID && z.Stocks == r.Stocks && z.Catch.Groups == 5714 && z.Catch.Spans == 27992 && z.Total.Observations.Eligible == r.Quoted && z.Total.Trades.Buys == z.Total.Trades.Closed+z.Total.Trades.Open, "matrix coverage")
					axis.Points = append(axis.Points, projection(d, z))
				}
				axis.Additional = len(vals)
				count += axis.Additional
				rows[then] = append(rows[then], axis)
			}
		}
	}
	assert(count == m.settings(), "matrix count")
	for j, t := range m.terms {
		if !m.enabled(j) {
			continue
		}
		assert(len(rows[j]) == n, "matrix width")
		for i := range rows[j] {
			x := &rows[j][i]
			if m.Target == "" && i > j {
				mirror := rows[i][j]
				x.Points = slices.Insert(x.Points, 0, mirror.Points[0])
				x.Hash = r.Hash(jsonBytes([]string{x.Hash, mirror.Hash, plan}))
			}
			assert(x.Points[0].Value == 0 && len(x.Points) == 1+len(m.Delays), "matrix axis")
			dst[t.ID] = append(dst[t.ID], *x)
		}
	}
}

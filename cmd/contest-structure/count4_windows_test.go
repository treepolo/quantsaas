//go:build stage4capacity

package main

import (
	"crypto/sha256"
	"fmt"
	"strings"
	"testing"

	r "quantsaas/internal/saas/reversal"
	s "quantsaas/internal/saas/structures"
	u "quantsaas/internal/universe/structure"
)

// Theoretical work only. Bind parameters before counting distinct formula
// strings. No price series, candidate cross-product or performance comparison.
type shape4 struct {
	n              int
	entries, exits map[[32]byte]int
	probes         [32]u.Rule
	visit          func(u.Rule, bool, int)
	bind           func(int, int, int)
}

// Systematic midpoints, by first occurrence of each distinct formula. Use all
// 16 original exits, and 16 evenly spaced exits for the expanded sensitivity run.
func (t *shape4) sample(v u.Rule, entry bool, idx int) {
	for group, size := range []int{16, 968} {
		if entry {
			size = []int{799, 139287}[group]
		}
		k := idx * 16 / size
		if k >= 16 || idx != (2*k+1)*size/32 {
			continue
		}
		z := &t.probes[group*16+k]
		if entry {
			z.Enter = literal(v)
		} else {
			v.Enter = v.Leave
			z.Leave = literal(v)
			z.Horizon = v.Horizon
		}
	}
}

func (t *shape4) add(v u.Rule) {
	if t.entries == nil {
		t.entries = map[[32]byte]int{}
		t.exits = map[[32]byte]int{}
	}
	key := func(f string) [32]byte {
		q := v
		q.Enter = f
		expr := strings.NewReplacer("(", " ( ", ")", " ) ").Replace(literal(q))
		return sha256.Sum256([]byte(strings.Join(strings.Fields(expr), " ")))
	}
	in, out := key(v.Enter), key(fmt.Sprintf("%s / %d", v.Leave, v.Horizon))
	if _, ok := t.entries[in]; !ok {
		t.sample(v, true, len(t.entries))
		if t.visit != nil {
			t.visit(v, true, len(t.entries))
		}
		t.entries[in] = len(t.entries)
	}
	if _, ok := t.exits[out]; !ok {
		t.sample(v, false, len(t.exits))
		if t.visit != nil {
			t.visit(v, false, len(t.exits))
		}
		t.exits[out] = len(t.exits)
	}
	if t.bind != nil {
		t.bind(t.n, t.entries[in], t.exits[out])
	}
	t.n++
}
func (t *shape4) show(label string) {
	fmt.Printf("%s count=%d entries=%d exits_with_horizon=%d cross=%d\n", label, t.n, len(t.entries), len(t.exits), int64(len(t.entries))*int64(len(t.exits)))
}

func TestCapacity4Count(t *testing.T) {
	defer protect()()
	_, l, a := timedInput()
	count4(l, a)
}

func count4(l *s.Library, a *s.Article) []u.Rule {
	return visitRoles4(l, a, nil)
}
func visitRoles4(l *s.Library, a *s.Article, visit func(u.Rule, bool, int)) []u.Rule {
	return mapRoles4(l, a, visit, nil)
}
func mapRoles4(l *s.Library, a *s.Article, visit func(u.Rule, bool, int), bind func(int, int, int)) []u.Rule {
	var manifest delivery
	read("delivery-final.json", &manifest)
	var proof map[string]string
	read("library/"+l.Source.Evidence+".json", &proof)
	assert(r.Hash(jsonBytes(proof)) == l.Source.Evidence, "evidence")
	count := shape4{visit: visit, bind: bind}
	var extra []u.Rule
	next := 0
	for _, record := range a.Lineage {
		b := roundContent(record.Round)
		assert(r.Hash(jsonBytes(b)) == proof["result-"+record.Round], "input partition")
		for _, item := range b.Items {
			z := item.Rule
			assert(z.ID == l.Rules[next].ID, "id")
			next++
			count.add(z)
			for _, v := range z.Variants {
				newRule, e := z.Apply(v)
				must(e)
				extra = append(extra, newRule)
			}
		}
	}
	assert(count.n == 860 && len(extra) == 794, "basis")
	assert(len(count.entries) == 799 && len(count.exits) == 16, "basis role sizes")
	count.show("original")
	for _, z := range extra {
		count.add(z)
	}
	count.show("plus_nearby")
	axes := 0
	var twoAxes int
	for j, id := range l.Rules {
		if len(manifest.Studies[id.ID]) == 0 {
			continue
		}
		page, e := l.Load(j)
		must(e)
		original := page.Item.Rule
		if len(manifest.Studies[id.ID]) == 2 {
			twoAxes++
		}
		for _, sweep := range manifest.Studies[id.ID] {
			assert(s.Code.MatchString(sweep.Code), "sweep")
			var in s.Batch
			read("batch-"+sweep.Code+".json", &in)
			assert(len(in.Rules) == 1 && in.Rules[0].ID == id.ID, "scale")
			hit := false
			for _, axis := range page.Axes {
				if axis.Parameter != sweep.Parameter || len(axis.Points) != 239 {
					continue
				}
				batch := verifyBatch(in)
				assert(r.Hash(jsonBytes(batch)) == axis.Hash, "binding")
				hit = true
				for _, c := range in.Rules[0].Variants {
					q, e := original.Apply(c)
					must(e)
					count.add(q)
				}
				break
			}
			assert(hit, "missing axis")
			axes++
		}
	}
	assert(axes == 241 && count.n == 58532, "axis totals")
	count.show("plus_scales")
	fmt.Printf("two_axes=%d joint_grid=%d\n", twoAxes, twoAxes*239*239)
	for _, name := range manifest.Matrices {
		assert(s.Code.MatchString(name), "matrix")
		m := loadMatrix(name)
		assert(r.Hash(jsonBytes(m.matrixPlan)) == proof["matrix-"+name], "matrix plan")
		for j := range m.terms {
			if !m.enabled(j) {
				continue
			}
			for from := 0; from < len(m.terms); from += m.Width {
				for _, z := range m.batch(j, from).Rules {
					count.add(z)
					for _, c := range z.Variants {
						v, e := z.Apply(c)
						must(e)
						count.add(v)
					}
				}
			}
		}
	}
	assert(count.n == l.Source.Tests, "all settings")
	assert(len(count.entries) == 139287 && len(count.exits) == 968, "expanded role sizes")
	count.show("plus_sequences")
	return count.probes[:]
}

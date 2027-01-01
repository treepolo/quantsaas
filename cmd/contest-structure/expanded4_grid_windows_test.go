//go:build stage4capacity

package main

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"

	r "quantsaas/internal/saas/reversal"
	s "quantsaas/internal/saas/structures"
	u "quantsaas/internal/universe/structure"
)

const (
	regular4 = 29766
	sources4 = 171974
)

// The first part of the grid is already bound. Sequence entries can be
// represented exactly by two operand masks, including the prior-only span.
// Off and permission to enter must remain separate if the value is missing.
type gridSpec4 struct {
	Archive, Source string
	Identity        [][2]int
	Entry           [][2]int // positive expression, -1; or two non-zero expressions
	Exit            [][2]int // expression, horizon
	Expressions     []string
}

func logDir4() string {
	id := os.Getenv("QS_TIMING_RUN")
	assert(s.Code.MatchString(id), "invalid measurement id")
	return filepath.Join(".cache", "fast4", id)
}
func (x *gridSpec4) compile() *u.Program {
	rules := make([]u.Rule, len(x.Expressions))
	for i, exp := range x.Expressions {
		rules[i] = u.Rule{Enter: exp, Leave: "0", Horizon: 1}
	}
	c, e := u.Compile(rules, s.Fields())
	must(e)
	return c
}

func (x *gridSpec4) check(m input4) {
	assert(x.Archive == m.Archive && x.Source == os.Getenv("QS_TIMING_HASH"), "unexpected training inputs")
	assert(len(x.Identity) == sources4 && len(x.Entry) == entryCount4 && len(x.Exit) == exitCount4, "incorrect grid")
	var ni, no int
	for i, pair := range x.Identity {
		a, b := pair[0], pair[1]
		assert(a >= 0 && a <= ni && b >= 0 && b <= no, "source identity mismatch")
		if a == ni {
			ni++
		}
		if b == no {
			no++
		}
		if i < len(m.EnterMap) {
			assert(m.EnterMap[i] == a && m.LeaveMap[i] == b, "original identity mismatch")
		}
	}
	assert(ni == len(x.Entry) && no == len(x.Exit), "unused role")
	valid := func(k int) bool { return k >= 0 && k < len(x.Expressions) }
	for i, z := range x.Entry {
		assert(valid(z[0]) && ((i < regular4 && z[1] == -1) || (i >= regular4 && valid(z[1]))), "incomplete entry")
	}
	for _, z := range x.Exit {
		assert(valid(z[0]) && z[1] > 0 && z[1] <= dates4, "incomplete exit")
	}
}
func expandedGrid4(l *s.Library, a *s.Article, m input4) *gridSpec4 {
	x := &gridSpec4{Archive: m.Archive, Source: os.Getenv("QS_TIMING_HASH")}
	intern := map[string]int{}
	expr := func(exp string) int {
		if i, ok := intern[exp]; ok {
			return i
		}
		i := len(x.Expressions)
		x.Expressions = append(x.Expressions, exp)
		intern[exp] = i
		return i
	}
	visit := func(z u.Rule, isEntry bool, i int) {
		if !isEntry {
			z.Enter = z.Leave
			assert(i == len(x.Exit), "exit order")
			x.Exit = append(x.Exit, [2]int{expr(literal(z)), z.Horizon})
			return
		}
		assert(i == len(x.Entry), "entry order")
		if i < regular4 {
			x.Entry = append(x.Entry, [2]int{expr(literal(z)), -1})
			return
		}
		// These are the exact structures emitted by sequenceStudy.batch.
		// Reject any new shape rather than interpreting a different program.
		const prefix = "(and (if same "
		const middle = " (since span "
		left, tail, ok := strings.Cut(strings.TrimPrefix(z.Enter, prefix), middle)
		assert(ok && strings.HasPrefix(z.Enter, prefix) && strings.HasPrefix(tail, left+")) ") && strings.HasSuffix(tail, ")"), "unrecognized sequence")
		right := tail[len(left)+3 : len(tail)-1]
		same, sok := z.Params["same"]
		span, wok := z.Params["span"]
		assert(sok && wok && len(z.Params) == 2 && (same == 0 || same == 1) && span >= 1 && span <= 240 && float64(int(span)) == span, "sequence controls")
		assert(z.Enter == prefix+left+middle+left+")) "+right+")", "sequence expansion")
		if same == 0 {
			left = "(since " + strconv.Itoa(int(span)) + " " + left + ")"
		}
		x.Entry = append(x.Entry, [2]int{expr(left), expr(right)})
	}
	mapRoles4(l, a, visit, func(i, k, j int) {
		assert(i == len(x.Identity), "missing identity")
		x.Identity = append(x.Identity, [2]int{k, j})
	})
	x.check(m)
	return x
}
func TestSpeed4Grid(t *testing.T) {
	defer protect()()
	o, l, a := timedInput()
	m := loadMeta4(o, l)
	grid := expandedGrid4(l, a, m)
	runtime.GC()
	c := grid.compile()
	ops, n, peak := c.Capacity4Stats()
	b := jsonBytes(grid)
	writeNew(filepath.Join(logDir4(), "grid.json"), b)
	fmt.Printf("expanded_roles=%d leaves=%d nodes=%d live_peak=%d fields=%d operations=%v\n", len(grid.Entry)+len(grid.Exit), len(grid.Expressions), n, peak, len(c.Inputs), ops)
	fmt.Printf("mapped=%d instances=%d roles=%d grid_sha=%s\n", len(grid.Identity), int64(sources4)*sources4, entryCount4*exitCount4, r.Hash(b))
}

package structures

import (
	"fmt"
	r "quantsaas/internal/saas/reversal"
	u "quantsaas/internal/universe/structure"
	"regexp"
	"strings"
)

// Local identifiers are data, never paths. A batch is a storage/compute unit,
// not a selection step. Multiple batches may belong to the same research round.
var Code = regexp.MustCompile("^[a-z][a-z0-9_-]{0,39}$")

type Batch struct {
	Round, Label, Parent, Notes string
	Rules                       []u.Rule
}
type Partition struct {
	Metadata   Meta
	SourceHash string
	Items      []Item
}

func (b Batch) Prepare() (*Partition, []u.Rule, []*Result, error) {
	if !Code.MatchString(b.Round) || b.Label == "" || b.Parent == "" || b.Notes == "" || len(b.Rules) < 1 || len(b.Rules) > 64 {
		return nil, nil, nil, Err
	}
	cv := Coverage{From: Epoch, To: End, Origin: Origin, Archive: Archive, Edition: Version, Stocks: r.Stocks, Quotes: r.Quoted, Spans: 27992, Groups: 5714, Rules: len(b.Rules)}
	batch := &Partition{Metadata: Meta{b.Round, b.Label, b.Parent, b.Notes, cv}, Items: make([]Item, len(b.Rules))}
	ids := map[string]bool{}
	var flat []u.Rule
	var dst []*Result
	for j, v := range b.Rules {
		if !Code.MatchString(v.ID) || ids[v.ID] || len(v.Variants) > 256 {
			return nil, nil, nil, Err
		}
		for _, val := range []string{v.Family, v.Name, v.Idea, v.Prediction, v.Falsifier, v.Scope, v.Parent, v.Enter, v.Leave} {
			if strings.TrimSpace(val) == "" || len(val) > 8192 {
				return nil, nil, nil, fmt.Errorf("%w: %s", Err, v.ID)
			}
		}
		ids[v.ID] = true
		out := &batch.Items[j]
		out.Rule = v
		out.Result = Result{ID: v.ID, Setting: "原設定"}
		flat = append(flat, v)
		dst = append(dst, &out.Result)
		out.Nearby = make([]Result, len(v.Variants))
		changes := map[string]bool{"原設定": true}
		for k, ch := range v.Variants {
			if ch.Name == "" || changes[ch.Name] || len(ch.Set) == 0 {
				return nil, nil, nil, Err
			}
			changes[ch.Name] = true
			e, err := v.Apply(ch)
			if err != nil {
				return nil, nil, nil, err
			}
			out.Nearby[k] = Result{ID: v.ID, Setting: ch.Name}
			flat = append(flat, e)
			dst = append(dst, &out.Nearby[k])
		}
	}
	batch.Metadata.Coverage.Tests = len(flat)
	return batch, flat, dst, nil
}

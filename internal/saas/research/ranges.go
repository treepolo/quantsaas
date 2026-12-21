package research

import (
	"encoding/json"
	"fmt"
	"math"
	core "quantsaas/internal/researchcore"
	"sort"
	"strings"
)

// Observations use only the selection interval. A range learned with one
// period is a starting grid, not an equivalence claim for other periods.
func thresholds(q Request, bars map[string][]core.Bar) (Request, error) {
	q.Axes = append([]Axis(nil), q.Axes...)
	for i, a := range q.Axes {
		if len(a.Values) != 0 || !strings.HasSuffix(a.Path, ".value") {
			continue
		}
		parts := strings.Split(a.Path, ".")
		j := len(parts) - 2
		if j < 1 {
			return q, fmt.Errorf("常數需有比較指標")
		}
		switch parts[j] {
		case "left":
			parts[j] = "right"
		case "right":
			parts[j] = "left"
		default:
			return q, fmt.Errorf("常數需有比較指標")
		}
		obj, _, e := locate(q.Plan, strings.Join(parts, "."))
		if e != nil {
			return q, e
		}
		var input core.Input
		b, e := json.Marshal(obj)
		if e != nil {
			return q, e
		}
		if e = json.Unmarshal(b, &input); e != nil {
			return q, e
		}
		if input.Kind == "value" {
			return q, fmt.Errorf("兩側都是常數，請設定搜尋範圍")
		}
		observations := map[float64]struct{}{}
		for _, key := range q.Instruments {
			data := bars[key]
			values, err := core.Indicator(data[:len(data)-q.Holdout], input)
			if err != nil {
				return q, err
			}
			for k, v := range values {
				if data[k].Time*1000 < q.Start || math.IsNaN(v) || math.IsInf(v, 0) {
					continue
				}
				observations[v] = struct{}{}
			}
		}
		if len(observations) == 0 {
			return q, fmt.Errorf("暖機後沒有可用門檻")
		}
		distinct := make([]float64, 0, len(observations))
		for v := range observations {
			distinct = append(distinct, v)
		}
		sort.Float64s(distinct)
		vals := make([]any, 0, len(distinct)*2)
		add := func(v float64) {
			if math.IsInf(v, 0) || input.Kind == "rsi" && (v < 0 || v > 100) || input.Kind == "ibs" && (v < 0 || v > 1) {
				return
			}
			vals = append(vals, v)
		}
		add(math.Nextafter(distinct[0], math.Inf(-1)))
		for k, v := range distinct {
			add(v)
			if k+1 < len(distinct) {
				add(v/2 + distinct[k+1]/2)
			} else {
				add(math.Nextafter(v, math.Inf(1)))
			}
		}
		q.Axes[i].Values = vals
	}
	return q, nil
}

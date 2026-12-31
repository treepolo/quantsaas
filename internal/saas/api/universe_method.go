package api

import (
	"encoding/json"
	"errors"
	"gorm.io/gorm"
	"math"
	"quantsaas/internal/saas/store"
	"time"
)

type methodWindow struct{ TrainStart, TrainEnd, ValidationStart, ValidationEnd, TestStart, TestEnd string }
type methodSpec struct {
	Excluded, ObservationOnly []string
	Fixed                     *int
	Decisions                 []string
	Source                    uint
	Windows                   []methodWindow
	Selection                 string
}
type universeMethod struct {
	owner    uint
	request  methodSpec
	original universeSpec
}

func buildMethod(db *gorm.DB) universeBuilder {
	return func(owner uint, input json.RawMessage) (universeTask, error) {
		m := &universeMethod{owner: owner}
		if e := decodeUniverse(input, &m.request); e != nil {
			return nil, e
		}
		var source store.UniverseRun
		if m.request.Source == 0 || db.Where("owner = ? AND id = ? AND kind = ?", owner, m.request.Source, "portfolio").First(&source).Error != nil || source.Version != universeVersion {
			return nil, errors.New("缺少相容的交易方案來源")
		}
		if err := decodeUniverse(source.Input, &m.original); err != nil {
			return nil, err
		}
		if sealedSpec(m.original) {
			return nil, errSealed
		}
		if m.original.Role != "train" {
			return nil, errors.New("只能引用訓練設定")
		}
		switch m.request.Selection {
		case "fixed":
			if m.request.Fixed == nil || *m.request.Fixed < 0 {
				return nil, errors.New("固定重測需指定空間索引")
			}
		case "excess", "drawdown":
		default:
			return nil, errors.New("需指定選法")
		}
		for _, w := range m.request.Windows {
			if sealed(w.TrainStart, w.TestEnd) {
				return nil, errSealed
			}
			for _, s := range []string{w.TrainStart, w.TrainEnd, w.ValidationStart, w.ValidationEnd, w.TestStart, w.TestEnd} {
				if _, e := time.Parse(time.DateOnly, s); e != nil {
					return nil, e
				}
			}
			if !(w.TrainStart < w.TrainEnd && w.TrainEnd < w.ValidationStart && w.ValidationStart < w.ValidationEnd && w.ValidationEnd < w.TestStart && w.TestStart < w.TestEnd) {
				return nil, errors.New("分期必須依序且不可重疊")
			}
		}
		return m, nil
	}
}
func (m *universeMethod) Count() int { return len(m.request.Windows) }
func (m *universeMethod) Step(i int) (string, any, any, error) {
	w := m.request.Windows[i]
	spec := m.original
	spec.Excluded = append(append([]string{}, spec.Excluded...), m.request.Excluded...)
	spec.ObservationOnly = append(append([]string{}, spec.ObservationOnly...), m.request.ObservationOnly...)
	build := func(role, start, end string) (*studyTask, error) {
		spec.Role = role
		spec.Start = start
		spec.End = end
		raw, e := json.Marshal(spec)
		if e != nil {
			return nil, e
		}
		task, e := studyBuilder("portfolio")(m.owner, raw)
		if e != nil {
			return nil, e
		}
		return task.(*studyTask), nil
	}
	if m.request.Fixed != nil {
		if m.request.Selection != "fixed" {
			return "", nil, nil, errors.New("固定重測與重新尋優不可混用")
		}
		spec.Search.Method = "custom"
		spec.Search.Custom = []int{*m.request.Fixed}
		spec.Search.Budget = 1
	}
	train, e := build("train", w.TrainStart, w.TrainEnd)
	if e != nil {
		return "", nil, nil, e
	}
	best, score := -1, math.Inf(-1)
	var trials []studySummary
	failures := 0
	var selected studySummary
	for j := 0; j < train.Count(); j++ {
		state, v, _, e := train.Step(j)
		if e != nil {
			return "", nil, nil, e
		}
		s := v.(studySummary)
		trials = append(trials, s)
		if state == "failed" {
			failures++
		}
		if state != "valid" {
			continue
		}
		value := s.Performance.Excess
		if m.request.Selection == "drawdown" {
			value = s.Performance.Drawdown
		}
		if value > score {
			selected = s
			score = value
			best = s.Index
		}
	}
	if best < 0 {
		if failures > 0 {
			return "failed", map[string]any{"window": w, "error": "訓練計算失敗", "failed": failures}, trials, nil
		}
		return "conflict", map[string]any{"window": w, "error": "訓練期沒有可評估方案"}, trials, nil
	}
	spec.Excluded = m.original.Excluded
	spec.ObservationOnly = m.original.ObservationOnly
	spec.Search.Method = "custom"
	spec.Search.Custom = []int{best}
	spec.Search.Budget = 1
	out := map[string]any{"window": w, "train": selected, "selection": m.request.Selection}
	out["failed"] = failures
	out["source"] = m.request.Source
	out["decisions"] = m.request.Decisions
	out["index"] = best
	out["train_excluded"] = m.request.Excluded
	out["train_observation_only"] = m.request.ObservationOnly
	for _, f := range [][3]string{{"validation", w.ValidationStart, w.ValidationEnd}, {"test", w.TestStart, w.TestEnd}} {
		run, e := build(f[0], f[1], f[2])
		if e != nil {
			return "", nil, nil, e
		}
		state, v, _, e := run.Step(0)
		if e != nil {
			return "", nil, nil, e
		}
		out[f[0]] = v
		if state != "valid" {
			return state, out, trials, nil
		}
	}
	return "valid", out, trials, nil
}

package universefeed

import (
	"context"
	"errors"
	"fmt"
	"math"
	"sort"
	"strings"
)

func normalizeOTC(fields, row []string) error {
	for i, f := range fields {
		if strings.TrimSpace(f) == "現金增資股數" && i < len(row) && len(row) >= 16 {
			row[15] = row[i]
			return nil
		}
	}
	return errors.New("缺少上櫃現金增資股數欄位")
}

// Early TWSE records may truncate the reference to cents and round the
// distributed shares per thousand to tenths. Reconstruct the ratio implied
// by the six-decimal total adjustment. Never infer a missing distribution.
func trainingReference(row []string, cash, ratio float64) bool {
	if len(row) < 6 {
		return false
	}
	if matchesReference(row, cash, ratio) {
		return true
	}
	return corroborateSharePrecision(row, cash, ratio)
}

func corroborateSharePrecision(row []string, cash, ratio float64) bool {
	day := rocDay(row[0])
	b, ok1 := number(row[3])
	ref, ok2 := number(row[4])
	adj, ok3 := number(row[5])
	exact := b - adj
	if !ok1 || !ok2 || !ok3 || day < "2012-01-01" || day > "2017-12-31" || ratio <= 1 || adj <= 0 || exact <= 0 || math.Floor(exact*100+1e-7) != math.Round(ref*100) {
		return false
	}
	implied := (b - cash) / exact
	return math.Abs(implied-ratio) <= 0.00005+1e-6/exact
}

// TrainingAction keeps the exchange's reference data for a separate reconciliation.
// The event remains pending if an official detail is unavailable.
type TrainingAction struct {
	Symbol string
	Distribution
	Before, Reference float64
	Reconciled        bool `json:",omitempty"`
}

func TrainingActions(ctx context.Context, src string, year int, prev []TrainingAction, save func(TrainingAction) error) error {
	if year < 2012 || year > 2017 {
		return errors.New("非暖機或訓練年度")
	}
	switch src {
	case "TWT49U", "TWTAUU", "exDailyQ", "revivt":
	default:
		return errors.New("未知來源")
	}
	rows, e := report(ctx, src, year)
	if e != nil {
		return e
	}
	keys := make([]string, 0, len(rows))
	for k := range rows {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	duplicate := map[string]bool{}
	done := map[string]TrainingAction{}
	for _, old := range prev {
		if !old.Incomplete && old.Official == src {
			id := old.Symbol + "/" + old.Day
			if _, present := done[id]; present {
				duplicate[id] = true
			}
			done[id] = old
		}
	}
	for _, k := range keys {
		if len(k) != 4 || k[0] == '0' || strings.HasPrefix(k, "91") || digits.FindString(k) != k {
			continue
		}
		for _, r := range rows[k] {
			date := rocDay(r[0])
			before, _ := number(r[3])
			ref, _ := number(r[4])
			ev, ok := done[k+"/"+date]
			if !ok || duplicate[k+"/"+date] || ev.Before != before || ev.Reference != ref {
				if src == "TWT49U" || src == "TWTAUU" {
					idx := 11
					if src == "TWTAUU" {
						idx = 10
					}
					if len(r) > idx && strings.Contains(r[idx], ",") {
						id, d, _ := strings.Cut(r[idx], ",")
						// TWTAUU uses the disclosure file date, not the reopening day.
						if strings.TrimSpace(id) != k || rocDay(d) == "" || rocDay(d) > "2017-12-31" || src == "TWT49U" && rocDay(d) != date {
							return fmt.Errorf("明細鍵不符 %s %s %s", src, k, date)
						}
					}
				}
				act, complete := eventWithReference(ctx, src, r, trainingReference)
				act.Incomplete = !complete
				ev = TrainingAction{Symbol: k, Distribution: act, Before: before, Reference: ref}
				ev.Reconciled = src == "TWT49U" && complete && !act.PaidIssue && !matchesReference(r, act.Dividend, max(1., act.Split))
			}
			if e = save(ev); e != nil {
				return e
			}
		}
	}
	return nil
}

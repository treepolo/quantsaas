package universefeed

import (
	"context"
	"errors"
	"fmt"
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

// TrainingAction keeps the exchange's reference data for a separate reconciliation.
// The event remains pending if an official detail is unavailable.
type TrainingAction struct {
	Symbol string
	Distribution
	Before, Reference float64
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
	done := map[string]TrainingAction{}
	for _, old := range prev {
		if !old.Incomplete && old.Official == src {
			done[old.Symbol+"/"+old.Day] = old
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
			if !ok || ev.Before != before || ev.Reference != ref {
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
				act, complete := officialEvent(ctx, src, r)
				act.Incomplete = !complete
				ev = TrainingAction{k, act, before, ref}
			}
			if e = save(ev); e != nil {
				return e
			}
		}
	}
	return nil
}

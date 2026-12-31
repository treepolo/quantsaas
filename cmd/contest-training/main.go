// Command contest-training prepares inputs only. It never runs a study.
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	train "quantsaas/internal/saas/contesttrain"
	feed "quantsaas/internal/saas/universefeed"
)

const root = "data/contest-training"

func actions() error {
	dir := filepath.Join(root, "actions")
	if e := os.MkdirAll(dir, 0700); e != nil {
		return e
	}
	pending := 0
	for y := 2012; y <= 2017; y++ {
		for _, src := range []string{"exDailyQ", "revivt", "TWTAUU", "TWT49U"} {
			if src == "revivt" && y == 2012 {
				continue
			}
			p := filepath.Join(dir, fmt.Sprintf("%s-%d.json", src, y))
			if _, e := os.Stat(p); e == nil {
				continue
			}
			var old []feed.TrainingAction
			if b, e := os.ReadFile(p + ".partial"); e == nil {
				if e = json.Unmarshal(b, &old); e != nil {
					return e
				}
			}
			var rows []feed.TrainingAction
			n := 0
			e := feed.TrainingActions(context.Background(), src, y, old, func(v feed.TrainingAction) error {
				if v.Incomplete {
					n++
				}
				rows = append(rows, v)
				if len(rows)%40 == 0 {
					return write(p+".partial", rows)
				}
				return nil
			})
			if e != nil || len(rows) == 0 {
				fmt.Println(src, y, "年度表未完成", e)
				pending++
				continue
			}
			if n > 0 {
				p += ".partial"
				pending += n
			}
			if e = write(p, rows); e != nil {
				return e
			}
			fmt.Println(src, y, len(rows), "待核", n)
		}
	}
	if pending != 0 {
		return fmt.Errorf("待核 %d", pending)
	}
	return nil
}
func write(path string, v any) error {
	b, e := json.Marshal(v)
	if e != nil {
		return e
	}
	if e = os.WriteFile(path+".new", b, 0600); e != nil {
		return e
	}
	return os.Rename(path+".new", path)
}
func run() error {
	if len(os.Args) != 2 {
		return fmt.Errorf("指定 bars、actions 或 seal")
	}
	switch os.Args[1] {
	case "bars":
		id, idx, e := train.PrepareBars("data/contest-v11", root)
		if e != nil {
			return e
		}
		fmt.Println("sessions", len(idx.Calendar), "symbols", len(idx.Members), "warm only", idx.WarmOnly)
		return write(filepath.Join(root, "bars.json"), id)
	case "seal":
		id, idx, e := train.Seal(root)
		if e != nil {
			return e
		}
		fmt.Printf("sealed %s sessions %d symbols %d reports %d actions %d paid %d reconciled %d duplicate_filings %d outside %d\n", id, len(idx.Calendar), len(idx.Members), idx.Reports, idx.Actions, idx.PaidIssues, idx.Reconciled, idx.DuplicateFilings, idx.OutsidePool)
		return write(filepath.Join(root, "source.json"), id)
	case "actions":
		return actions()
	default:
		return fmt.Errorf("未知操作")
	}
}
func main() {
	if e := run(); e != nil {
		fmt.Println(e)
		os.Exit(1)
	}
}

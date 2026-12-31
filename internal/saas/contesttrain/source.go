// Package contesttrain builds an immutable, account-scoped index of the
// authorised portion of the contest archive. Only the API computes events.
package contesttrain

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	feed "quantsaas/internal/saas/universefeed"
	"sort"
	"strings"
	"time"
)

const Root = "data/contest-training"
const Warm = "2012-01-01"
const Start = "2013-01-01"
const End = "2017-12-31"
const ArchiveOwner = 1
const Edition = "tw-training-1"

type Entry struct {
	Symbol, Hash string
}
type Index struct {
	Edition, Origin                                                string
	Calendar                                                       []string
	Members                                                        []Entry
	WarmOnly                                                       int
	Reports                                                        int
	Missing                                                        []string
	Actions, OutsidePool, PaidIssues, Reconciled, DuplicateFilings int
}
type Bar struct {
	I          int
	Market     string
	O, H, L, C float64
	Volume     int64
}
type Stock struct {
	Symbol string
	Bars   []Bar
	Events []feed.TrainingAction
}

func validID(id string) bool {
	if len(id) != 4 || id[0] == '0' || strings.HasPrefix(id, "91") {
		return false
	}
	for _, c := range id {
		if c < '0' || c > '9' {
			return false
		}
	}
	return true
}
func digest(b []byte) string { return fmt.Sprintf("%x", sha256.Sum256(b)) }
func store(dir string, v any) (string, error) {
	data, e := json.Marshal(v)
	if e != nil {
		return "", e
	}
	h := digest(data)
	name := filepath.Join(dir, h+".json")
	if prior, e := os.ReadFile(name); e == nil {
		if digest(prior) != h {
			return "", errors.New("既有版本毀損")
		}
		return h, nil
	}
	f, e := os.CreateTemp(dir, ".stage-")
	if e != nil {
		return "", e
	}
	defer os.Remove(f.Name())
	_, e = f.Write(data)
	if err := f.Close(); e == nil {
		e = err
	}
	if e != nil {
		return "", e
	}
	return h, os.Rename(f.Name(), name)
}
func read(dir, h string, v any) error {
	if _, e := hex.DecodeString(h); len(h) != 64 || e != nil {
		return errors.New("來源版本錯誤")
	}
	b, e := os.ReadFile(filepath.Join(dir, h+".json"))
	if e != nil || digest(b) != h {
		return errors.New("來源遺失或已改變")
	}
	return json.Unmarshal(b, v)
}
func account(root string, owner uint) string { return filepath.Join(root, fmt.Sprint(owner)) }
func Open(root string, owner uint, id string) (Index, error) {
	var idx Index
	if owner == 0 {
		return idx, errors.New("缺少帳戶")
	}
	if e := read(account(root, owner), id, &idx); e != nil {
		return idx, e
	}
	if idx.Edition != Edition || len(idx.Calendar) == 0 || len(idx.Members) == 0 {
		return idx, errors.New("事件來源版本不符")
	}
	for i, d := range idx.Calendar {
		if _, e := time.Parse(time.DateOnly, d); e != nil || d < Warm || d > End || i > 0 && d <= idx.Calendar[i-1] {
			return Index{}, errors.New("來源日期必須在 2012–2017")
		}
	}
	for i, m := range idx.Members {
		if !validID(m.Symbol) || i > 0 && m.Symbol <= idx.Members[i-1].Symbol {
			return Index{}, errors.New("來源代號或順序不符")
		}
	}
	return idx, nil
}
func Load(root string, owner uint, m Entry) (Stock, error) {
	var s Stock
	if e := read(account(root, owner), m.Hash, &s); e != nil {
		return Stock{}, e
	}
	if s.Symbol != m.Symbol {
		return Stock{}, errors.New("來源代號不符")
	}
	return s, nil
}

type daily struct {
	Day, Market, Hash string
	Members           []string
	Errors            []feed.Gap
}

// Restrict filenames before reading any member data. Require both exchanges
// for every session, including the verified number of sessions in each year.
func loadDays(archive string) ([]string, map[string]*Stock, string, error) {
	sessions := make([]string, 0, 1500)
	stocks := map[string]*Stock{}
	h := sha256.New()
	a := feed.Archive{Root: filepath.Join(archive, "archive"), Owner: ArchiveOwner}
	for i, n := range []int{250, 246, 248, 244, 244, 246} {
		prefix := fmt.Sprintf("%04d-", 2012+i)
		days := map[string]int{}
		for _, src := range []string{"twse", "tpex"} {
			files, e := filepath.Glob(filepath.Join(archive, "pool", src+"-"+prefix+"??-??.json"))
			if e != nil {
				return nil, nil, "", e
			}
			for _, p := range files {
				d := strings.TrimSuffix(strings.TrimPrefix(filepath.Base(p), src+"-"), ".json")
				if _, e := time.Parse(time.DateOnly, d); e != nil || d < Warm || d > End {
					return nil, nil, "", errors.New("檔名越界")
				}
				days[d]++
			}
		}
		if len(days) != n {
			return nil, nil, "", fmt.Errorf("%s交易日 %d / %d", prefix, len(days), n)
		}
		for d, count := range days {
			if count != 2 {
				return nil, nil, "", fmt.Errorf("日報不齊 %s", d)
			}
			sessions = append(sessions, d)
		}
	}
	sort.Strings(sessions)
	for i, d := range sessions {
		for _, src := range []string{"twse", "tpex"} {
			b, e := os.ReadFile(filepath.Join(archive, "pool", src+"-"+d+".json"))
			var row daily
			if e != nil || json.Unmarshal(b, &row) != nil || row.Day != d || row.Market != src || len(row.Members) == 0 {
				return nil, nil, "", fmt.Errorf("名冊不符 %s %s", src, d)
			}
			h.Write(b)
			m, e := a.Open(row.Hash)
			if e != nil || m.Request != (feed.Request{Source: src, Date: d}) || len(m.Parts) != 1 || m.Parts[0].Market != "TW" || fmt.Sprint(m.Parts[0].Year) != d[:4] {
				return nil, nil, "", fmt.Errorf("日報版本不符 %s %s", src, d)
			}
			quotes, e := a.Read(m.Parts[0])
			if e != nil {
				return nil, nil, "", e
			}
			bars := map[string]Bar{}
			for _, q := range quotes {
				if q.Date != d || q.Market != "TW" || q.Source != src || q.Basis != "raw" || q.Low <= 0 || q.Close < q.Low || q.Close > q.High || q.Open < q.Low || q.Open > q.High || bars[q.Symbol].C != 0 {
					return nil, nil, "", fmt.Errorf("行情與交易日不符 %s %s", src, d)
				}
				bars[q.Symbol] = Bar{i, src, q.Open, q.High, q.Low, q.Close, q.Volume}
			}
			missing := map[string]bool{}
			for _, g := range m.Gaps {
				if g.Date != d {
					return nil, nil, "", errors.New("缺報日期不符")
				}
				if g.Reason == "日線不完整" {
					missing[g.Symbol] = true
				}
			}
			for _, id := range row.Members {
				if !validID(id) {
					return nil, nil, "", fmt.Errorf("名冊資格不符 %s %s", d, id)
				}
				st := stocks[id]
				if st == nil {
					st = &Stock{Symbol: id}
					stocks[id] = st
				}
				if len(st.Bars) > 0 && st.Bars[len(st.Bars)-1].I >= i {
					return nil, nil, "", fmt.Errorf("同日重複 %s %s", d, id)
				}
				bar, ok := bars[id]
				if !ok {
					if !missing[id] {
						return nil, nil, "", fmt.Errorf("未分類缺報 %s %s", d, id)
					}
					bar = Bar{I: i, Market: src}
				}
				st.Bars = append(st.Bars, bar)
				delete(bars, id)
			}
			if len(bars) != 0 {
				return nil, nil, "", fmt.Errorf("行情不在名冊 %s %s", src, d)
			}
		}
	}
	return sessions, stocks, hex.EncodeToString(h.Sum(nil)), nil
}

// PrepareBars is separate from action collection so a network interruption
// does not invalidate verified history.
func PrepareBars(archive, root string) (string, Index, error) {
	cal, stocks, origin, e := loadDays(archive)
	if e != nil {
		return "", Index{}, e
	}
	idx := Index{Edition: "raw-training-1", Origin: origin, Calendar: cal}
	dir := account(root, ArchiveOwner)
	if e = os.MkdirAll(dir, 0700); e != nil {
		return "", idx, e
	}
	for k, s := range stocks {
		if cal[s.Bars[len(s.Bars)-1].I] < Start {
			idx.WarmOnly++
			continue
		}
		h, e := store(dir, s)
		if e != nil {
			return "", idx, e
		}
		idx.Members = append(idx.Members, Entry{k, h})
	}
	sort.Slice(idx.Members, func(i, j int) bool { return idx.Members[i].Symbol < idx.Members[j].Symbol })
	id, e := store(dir, idx)
	return id, idx, e
}

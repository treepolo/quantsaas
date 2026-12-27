package api

import (
	"fmt"
	"quantsaas/internal/saas/universefeed"
	"sort"
	"time"
)

type memberInterval struct {
	ID, First, Last, Published string
	ObserveOnly                bool
	Groups                     []string
}

func (s *universeSpec) validateCalendar() error {
	for key, spans := range s.History {
		if key == "" || len(spans) == 0 {
			return fmt.Errorf("空白歷史名冊 %s", key)
		}
		sort.Slice(spans, func(i, j int) bool { return spans[i].First < spans[j].First })
		for i, v := range spans {
			for _, d := range []string{v.First, v.Published} {
				if _, e := time.Parse(time.DateOnly, d); e != nil {
					return fmt.Errorf("%s 名冊日期 %s", key, d)
				}
			}
			if v.Last != "" {
				if _, e := time.Parse(time.DateOnly, v.Last); e != nil || v.Last < v.First {
					return fmt.Errorf("%s 失效日期無效", key)
				}
			}
			if v.ID == "" || i > 0 && (spans[i-1].Last == "" || spans[i-1].Last >= v.First) {
				return fmt.Errorf("%s 身分不明或期間重疊", key)
			}
		}
	}
	return nil
}
func (s *universeSpec) resolve(key, day string) memberInterval {
	spans, ok := s.History[key]
	if !ok {
		return memberInterval{ID: s.Members[key]}
	}
	for _, v := range spans {
		if day >= v.First && day >= v.Published && (v.Last == "" || day <= v.Last) {
			return v
		}
	}
	return memberInterval{}
}
func (s *universeSpec) session(q universefeed.Quote) (int64, int64, error) {
	open, known, e := sessionTimes(q)
	if e != nil {
		return 0, 0, e
	}
	if d, ok := s.Calendar[q.Market][q.Date]; ok {
		if d.Closed || d.OpenMS <= 0 || d.KnownMS <= d.OpenMS {
			return 0, 0, fmt.Errorf("%s %s 行情與市場時間不符", q.Market, q.Date)
		}
		open = d.OpenMS
		known = max(d.KnownMS, known)
	}
	return open, known, nil
}

type sessionOverride struct {
	OpenMS, KnownMS int64
	Closed          bool
}

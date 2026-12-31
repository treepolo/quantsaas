package api

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/gin-gonic/gin"
	"os"
	"quantsaas/internal/saas/universefeed"
	"strings"
	"sync"
	"time"
)

// Rate-limit free endpoints across accounts in the native service.
var universeRate = struct {
	sync.Mutex
	next map[string]time.Time
}{next: map[string]time.Time{}}

func reserveFeed(source string) time.Duration {
	key, interval := source, time.Duration(0)
	if strings.HasPrefix(source, "finmind-") {
		key = "finmind"
		interval = 12100 * time.Millisecond
	}
	if source == "massive" {
		interval = 12100 * time.Millisecond
	}
	if source == "alpaca" {
		interval = 310 * time.Millisecond
	}
	if interval == 0 {
		return 0
	}
	universeRate.Lock()
	defer universeRate.Unlock()
	now := time.Now()
	next := universeRate.next[key]
	if next.Before(now) {
		next = now
	}
	universeRate.next[key] = next.Add(interval)
	return next.Sub(now)
}
func (t *fetchUniverse) wait(i int) time.Duration { return reserveFeed(t.Requests[i].Source) }

type fetchUniverse struct {
	Requests  []universefeed.Request
	Directory string
	archive   universefeed.Archive
}

func universeDirectory(c *gin.Context) {
	d, e := universefeed.DirectorySnapshot(c.Param("source"))
	if e != nil {
		c.JSON(422, gin.H{"error": e.Error()})
		return
	}
	c.JSON(200, d)
}

func buildUniverseFetch(owner uint, input json.RawMessage) (universeTask, error) {
	t := &fetchUniverse{archive: universeArchive(owner)}
	if e := decodeUniverse(input, t); e != nil {
		return nil, e
	}
	for _, r := range t.Requests {
		if sealedFetch(r) {
			return nil, errSealed
		}
		if e := r.Validate(); e != nil {
			return nil, e
		}
	}
	return t, nil
}
func universeArchive(owner uint) universefeed.Archive {
	return universefeed.Archive{Root: "data/universe", Owner: owner}
}
func (t *fetchUniverse) Count() int { return len(t.Requests) }
func (t *fetchUniverse) Step(i int) (string, any, any, error) {
	r := t.Requests[i]
	c := universefeed.Client{MassiveKey: os.Getenv("MASSIVE_API_KEY"), AlpacaID: os.Getenv("APCA_API_KEY_ID"), AlpacaSecret: os.Getenv("APCA_API_SECRET_KEY")}
	b, e := c.Fetch(r, time.Now())
	if errors.Is(e, universefeed.ErrNoQuotes) && strings.HasPrefix(r.Source, "finmind-") {
		if len(b.Gaps) == 0 {
			b.Gaps = []universefeed.Gap{{Date: r.Date, Symbol: r.Symbol, Reason: e.Error()}}
		}
		return "gaps", map[string]any{"source": r.Source, "symbol": r.Symbol, "from": r.Date, "end": r.End, "rows": 0, "gaps": len(b.Gaps), "reason": e.Error()}, b.Gaps, nil
	}
	if e != nil {
		return "", nil, nil, e
	}
	if r.Symbol != "" && len(b.Quotes) > 0 {
		a, err := universefeed.ActionsThrough(context.Background(), b.Quotes[0].Market+"/"+r.Symbol, r.Date, r.End, actionTime(max(r.Date, r.End)))
		if err == nil {
			b.Corporate = &a
			for _, n := range a.Notices {
				b.Gaps = append(b.Gaps, universefeed.Gap{Date: n.First, Symbol: r.Symbol, Reason: n.Reason + " ～" + n.Last})
			}
		} else {
			b.Gaps = append(b.Gaps, universefeed.Gap{Date: r.Date, Symbol: r.Symbol, Reason: "權息未取得：" + err.Error()})
		}
	}
	hash, e := t.archive.Save(r, b)
	if e != nil {
		return "", nil, nil, e
	}
	state := "saved"
	if len(b.Gaps) > 0 {
		state = "gaps"
	}
	return state, map[string]any{"manifest": hash, "source": r.Source, "rows": len(b.Quotes), "gaps": len(b.Gaps), "retrieved_ms": b.RetrievedMS}, b.Gaps, nil
}

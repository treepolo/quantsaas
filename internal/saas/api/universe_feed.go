package api

import (
	"encoding/json"
	"os"
	"quantsaas/internal/saas/universefeed"
	"time"
)

type fetchUniverse struct {
	Requests []universefeed.Request
	archive  universefeed.Archive
}

func buildUniverseFetch(owner uint, input json.RawMessage) (universeTask, error) {
	t := &fetchUniverse{archive: universeArchive(owner)}
	if e := decodeUniverse(input, t); e != nil {
		return nil, e
	}
	for _, r := range t.Requests {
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
	if e != nil {
		return "", nil, nil, e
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

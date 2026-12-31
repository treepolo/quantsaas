package api

import (
	"encoding/json"
	"strconv"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	train "quantsaas/internal/saas/contesttrain"
	r "quantsaas/internal/saas/reversal"
	"quantsaas/internal/saas/store"
	s "quantsaas/internal/saas/structures"
)

type structureTask struct {
	library *s.Library
	article *s.Article
}
type structureInput struct {
	Run     uint
	Archive string
}

func sourceStructure(db *gorm.DB, owner uint, raw json.RawMessage) (structureInput, error) {
	var in structureInput
	if owner != train.ArchiveOwner || decodeUniverse(raw, &in) != nil || in.Run != 2 || !r.ManifestID(in.Archive) {
		return in, s.Err
	}
	var x store.UniverseRun
	if tx := db.Where("owner=? AND id=? AND version=? AND kind=? AND digest=? AND status=? AND total=? AND done=?", owner, in.Run, universeVersion, "reverse", s.Origin, "completed", r.Results, r.Results).Limit(1).Find(&x); tx.Error != nil || tx.RowsAffected != 1 {
		return in, s.Err
	}
	v, e := sourceReverse(db, owner, x.Input)
	if e != nil || v.Archive != s.Archive {
		return in, s.Err
	}
	return in, nil
}

// Load from the fixed root. Never accept a rule, ticker, path, date range,
// submitted score, model or market from a client.
func buildStructure(db *gorm.DB) universeBuilder {
	return func(owner uint, raw json.RawMessage) (universeTask, error) {
		v, e := sourceStructure(db, owner, raw)
		if e != nil {
			return nil, e
		}
		l, a, e := s.Open(v.Archive)
		if e != nil {
			return nil, e
		}
		return &structureTask{l, a}, nil
	}
}
func (t *structureTask) Count() int { return 1 + len(t.library.Rules) }
func (t *structureTask) Step(j int) (string, any, any, error) {
	if j == 0 {
		return "valid", t.library.Source, []s.Article{*t.article}, nil
	}
	page, e := t.library.Load(j - 1)
	if e != nil {
		return "", nil, nil, e
	}
	return "valid", page.Head(), []s.Sheet{page}, nil
}

// Serve completed, owner-scoped results from the same persisted state as
// /results. No fresh signal generation, date expansion or archive dependency.
func (q *universeQueue) structure(c *gin.Context) {
	run := getUniverse(c)
	if run.Kind != "structure" || run.Owner != train.ArchiveOwner || run.Status != "completed" || run.Total != run.Done || run.Total < 2 {
		c.Status(409)
		return
	}
	args := c.Request.URL.Query()
	for k, v := range args {
		if len(v) != 1 || (k != "step" && k != "view" && k != "axis" && k != "offset" && k != "limit") {
			c.Status(400)
			return
		}
	}
	step, e := strconv.Atoi(c.DefaultQuery("step", "0"))
	axis, e1 := strconv.Atoi(c.DefaultQuery("axis", "0"))
	start, e2 := strconv.Atoi(c.DefaultQuery("offset", "0"))
	n, e3 := strconv.Atoi(c.DefaultQuery("limit", "25"))
	view := c.DefaultQuery("view", "report")
	if e != nil || e1 != nil || e2 != nil || e3 != nil || start < 0 || n < 1 || n > 200 || axis < 0 || step < 0 || step >= run.Total {
		c.Status(400)
		return
	}
	if _, e := sourceStructure(q.db, run.Owner, run.Input); e != nil {
		c.Status(409)
		return
	}
	var item store.UniverseResult
	if q.db.Where("run_id=? AND step=? AND state=?", run.ID, step, "valid").First(&item).Error != nil {
		c.Status(404)
		return
	}
	send := func(length int, rows func(int, int) any) {
		if start > length {
			c.Status(400)
			return
		}
		c.JSON(200, gin.H{"step": step, "view": view, "offset": start, "total": length, "rows": rows(start, min(length, start+n))})
	}
	if step == 0 {
		var v []s.Article
		if json.Unmarshal(item.Detail, &v) != nil || len(v) != 1 {
			c.Status(409)
			return
		}
		switch view {
		case "report":
			send(len(v[0].Findings), func(i, j int) any { return v[0].Findings[i:j] })
		case "sources":
			send(len(v[0].Lineage), func(i, j int) any { return v[0].Lineage[i:j] })
		default:
			c.Status(400)
		}
		return
	}
	var raw []s.Sheet
	if json.Unmarshal(item.Detail, &raw) != nil || len(raw) != 1 {
		c.Status(409)
		return
	}
	d := &raw[0]
	switch view {
	case "rule":
		c.JSON(200, d.Item.Rule)
	case "report":
		axes := []gin.H{}
		for _, a := range d.Axes {
			axes = append(axes, gin.H{"name": a.Name, "parameter": a.Parameter, "method": a.Method, "unit": a.Unit, "hash": a.Hash, "count": len(a.Points)})
		}
		c.JSON(200, gin.H{"head": d.Head(), "rule": d.Item.Rule, "result": d.Item.Result, "match": d.Match, "notes": d.Notes, "axes": axes})
	case "nearby":
		send(len(d.Item.Nearby), func(i, j int) any { return d.Item.Nearby[i:j] })
	case "pairs":
		send(len(d.Pair), func(i, j int) any { return d.Pair[i:j] })
	case "scale":
		if axis >= len(d.Axes) {
			c.Status(400)
			return
		}
		z := d.Axes[axis]
		send(len(z.Points), func(i, j int) any { return z.Points[i:j] })
	default:
		c.Status(400)
	}
}

package api

import (
	"bytes"
	"encoding/json"
	"errors"
	"gorm.io/gorm"
	"quantsaas/internal/saas/store"
)

type universeReplay struct {
	study    *studyTask
	original store.UniverseResult
	index    int
}

func (t universeReplay) Count() int { return 1 }
func (t universeReplay) Step(i int) (string, any, any, error) {
	state, summary, trace, e := t.study.evaluate(t.index, true)
	if e != nil {
		return "", nil, nil, e
	}
	data, e := json.Marshal(summary)
	if e != nil || state != t.original.State || !bytes.Equal(data, t.original.Summary) {
		return "", nil, nil, errors.New("重播未通過摘要比對，原紀錄未變更")
	}
	return "verified", summary, trace, nil
}
func buildReplay(db *gorm.DB) universeBuilder {
	return func(owner uint, input json.RawMessage) (universeTask, error) {
		var link struct {
			Run       uint
			Candidate *int
		}
		if decodeUniverse(input, &link) != nil || link.Candidate == nil || *link.Candidate < 0 || link.Run == 0 {
			return nil, errors.New("需要原研究及候選編號")
		}
		var r store.UniverseRun
		if db.Where("id = ? AND owner = ?", link.Run, owner).First(&r).Error != nil || r.Version != universeVersion || r.Kind != "portfolio" && r.Kind != "events" {
			return nil, errors.New("找不到相容來源")
		}
		var item store.UniverseResult
		if db.Where("run_id = ? AND step = ? AND state = ?", r.ID, *link.Candidate, "valid").First(&item).Error != nil {
			return nil, errors.New("無有效候選")
		}
		var summary studySummary
		if e := json.Unmarshal(item.Summary, &summary); e != nil {
			return nil, e
		}
		task, e := studyBuilder(r.Kind)(owner, r.Input)
		if e != nil {
			return nil, e
		}
		return universeReplay{task.(*studyTask), item, summary.Index}, nil
	}
}

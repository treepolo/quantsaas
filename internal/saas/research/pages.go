package research

import (
	"encoding/json"
	"errors"
	"gorm.io/gorm"
	"quantsaas/internal/saas/store"
)

func readSummary(db *gorm.DB, b store.ResearchBatch, n int) ([]Point, error) {
	if len(b.Summary) == 0 {
		if err := db.Select("data").First(&b, b.ID).Error; err != nil {
			return nil, err
		}
		b.Summary = b.Data
	}
	var rows []Point
	if json.Unmarshal(b.Summary, &rows) != nil || n < 1 || len(rows) == 0 || len(rows)%n != 0 {
		return nil, errors.New("研究快取格式損毀")
	}
	for i := range rows {
		rows[i].Analysis = nil
		classify(&rows[i])
	}
	return rows, nil
}
func CachedCount(db *gorm.DB, owner uint, digest string, n int) (int, error) {
	var b store.ResearchBatch
	tx := db.Select("id", "cursor", "summary").Where("owner=? AND digest=?", owner, digest).Order("cursor DESC").Limit(1).Find(&b)
	if tx.Error != nil || tx.RowsAffected == 0 {
		return 0, tx.Error
	}
	rows, e := readSummary(db, b, n)
	if e != nil {
		return 0, e
	}
	return b.Cursor + len(rows)/n, nil
}

// Cursor and until are candidate ordinals, never row offsets or sampled indices.
func Page(db *gorm.DB, owner uint, digest string, keys []string, cursor, until int) ([]Point, int, error) {
	out := []Point{}
	size := 0
	for i := 0; i < 16 && cursor < until && size < 512<<10; i++ {
		var b store.ResearchBatch
		tx := db.Select("id", "cursor", "summary").Where("owner=? AND digest=? AND cursor=?", owner, digest, cursor).Limit(1).Find(&b)
		if tx.Error != nil {
			return nil, cursor, tx.Error
		}
		if tx.RowsAffected == 0 {
			return nil, cursor, errors.New("快取進度不連續")
		}
		rows, e := readSummary(db, b, len(keys))
		if e != nil {
			return nil, cursor, e
		}
		for k, p := range rows {
			if p.Instrument != keys[k%len(keys)] || p.Index != rows[k-k%len(keys)].Index {
				return nil, cursor, errors.New("快取候選不一致")
			}
		}
		cursor += len(rows) / len(keys)
		if cursor > until {
			return nil, cursor, errors.New("請使用完整計算波次的游標")
		}
		out = append(out, rows...)
		if len(b.Summary) > 0 {
			size += len(b.Summary)
		} else {
			raw, _ := json.Marshal(rows)
			size += len(raw)
		}
	}
	return out, cursor, nil
}

package api

import (
	"encoding/json"
	"fmt"
	"gorm.io/gorm"
	"quantsaas/internal/saas/store"
)

type universeSource struct {
	ID   uint   `json:"id"`
	Hash string `json:"hash"`
}
type universeInventory []store.MarketDataVersion

func (t universeInventory) Count() int { return len(t) }
func (t universeInventory) Step(i int) (string, any, any, error) {
	v := t[i]
	state := "valid"
	if v.BarCount <= 0 || v.StartTimeMs > v.EndTimeMs || v.Timezone == "" {
		state = "gap"
	}
	return state, map[string]any{"version": v.ID, "symbol": v.Symbol, "market": v.Market, "bars": v.BarCount, "first_ms": v.StartTimeMs, "last_ms": v.EndTimeMs}, map[string]any{"source": v.DataSource, "hash": v.ContentHash, "timezone": v.Timezone, "calendar": v.CalendarVersion, "interval": v.Interval}, nil
}
func universeBuilders(db *gorm.DB) map[string]universeBuilder {
	return map[string]universeBuilder{
		"fetch":     buildUniverseFetch,
		"segments":  buildSegments,
		"reverse":   buildReverse(db),
		"structure": buildStructure(db),
		"events":    studyBuilder("events"),
		"portfolio": studyBuilder("portfolio"),
		"replay":    buildReplay(db),
		"product":   buildReplay(db),
		"method":    buildMethod(db),
		"inventory": func(owner uint, input json.RawMessage) (universeTask, error) {
			var req struct {
				Sources []universeSource `json:"sources"`
			}
			if err := decodeUniverse(input, &req); err != nil {
				return nil, err
			}
			items := make(universeInventory, len(req.Sources))
			for i, s := range req.Sources {
				if s.ID == 0 || s.Hash == "" {
					return nil, fmt.Errorf("缺少資料版本或雜湊")
				}
				tx := db.Where("id = ? AND owner_user_id = ? AND published = ? AND internal_only = ? AND content_hash = ?", s.ID, owner, true, false, s.Hash).Limit(1).Find(&items[i])
				if tx.Error != nil || tx.RowsAffected == 0 {
					return nil, fmt.Errorf("行情版本 %d 不存在、無權讀取或內容已變更", s.ID)
				}
			}
			for _, v := range items {
				if sealedMS(v.StartTimeMs, v.EndTimeMs) {
					return nil, errSealed
				}
			}
			return items, nil
		},
	}
}

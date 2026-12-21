package marketdata

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"reflect"
	"strings"
	"time"

	"gorm.io/gorm"
	saasstore "quantsaas/internal/saas/store"
)

type nightRepair struct {
	id, newName string
	minBars     int
	start       time.Time
}

func (s *Service) repairNight(ctx context.Context, t nightRepair) error {
	var inst saasstore.ResearchInstrument
	db := s.db.WithContext(ctx)
	err := db.Where("id = ?", t.id).Take(&inst).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	if inst.Symbol != t.id || inst.DataSource != DataSourceTAIFEX {
		return ErrUnsupportedInstrument
	}
	var count int64
	if err = db.Model(&saasstore.KLine{}).Where("symbol = ? AND interval = ? AND instrument_id = ? AND source = ?", t.id, "1d", t.id, DataSourceTAIFEX).Count(&count).Error; err != nil {
		return err
	}
	if !strings.Contains(inst.DisplayName, "獨立夜盤") && count >= int64(t.minBars) {
		return nil
	}
	before, err := nightHistory(db, t.id)
	if err != nil {
		return err
	}
	end := s.now().UnixMilli()
	rows, err := fetchTAIFEXTXKLines(ctx, s.yahooClient.HTTPClient, t.id, "1d", t.start.UnixMilli(), end)
	if err != nil {
		return err
	}
	return s.installNight(ctx, t, rows, end, inst.DisplayName, before)
}

func nightHistory(db *gorm.DB, id string) ([]saasstore.KLine, error) {
	var rows []saasstore.KLine
	err := db.Where("interval = ? AND (symbol = ? OR instrument_id = ?)", "1d", id, id).Order("open_time").Find(&rows).Error
	return rows, err
}

// 網路請求在交易外完成。交易內重新檢查舊資料與日盤，禁止以較短或缺段的序列覆蓋。
func (s *Service) installNight(ctx context.Context, t nightRepair, rows []BinanceKLine, end int64, oldName string, before []saasstore.KLine) error {
	if len(rows) == 0 {
		return errors.New("期交所未回傳行情")
	}
	start := t.start.UnixMilli()
	times := make(map[int64]bool, len(rows))
	for i, r := range rows {
		if r.OpenTime < start || r.OpenTime > end || r.OpenTime%86400000 != 0 || (i > 0 && rows[i-1].OpenTime >= r.OpenTime) {
			return fmt.Errorf("日期越界、重複或亂序 %d", r.OpenTime)
		}
		if !(r.Low > 0 && r.High >= math.Max(r.Open, r.Close) && r.Low <= math.Min(r.Open, r.Close) && r.Volume >= 0) || math.IsInf(r.High, 0) || math.IsInf(r.Volume, 0) {
			return fmt.Errorf("日線價格或成交量無效 %d", r.OpenTime)
		}
		times[r.OpenTime] = true
	}
	// 與下載器相同的分段，整段無交易資料時拒絕部分結果。
	const step = int64(26 * 86400000)
	for cur, k := start, 0; cur+step-86400000 <= end; cur += step {
		if k == len(rows) || rows[k].OpenTime >= cur+step {
			return fmt.Errorf("缺少期交所分段 %d", cur)
		}
		for k < len(rows) && rows[k].OpenTime < cur+step {
			k++
		}
	}
	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var inst saasstore.ResearchInstrument
		if err := tx.Where("id = ? AND symbol = ? AND data_source = ? AND display_name = ?", t.id, t.id, DataSourceTAIFEX, oldName).Take(&inst).Error; err != nil {
			return err
		}
		day := strings.TrimSuffix(t.id, "_NIGHT") + "_DAY"
		var daily []saasstore.KLine
		if err := tx.Where("symbol = ? AND interval = ? AND instrument_id = ? AND source = ?", day, "1d", day, DataSourceTAIFEX).Order("open_time").Find(&daily).Error; err != nil {
			return err
		}
		var prefix []BinanceKLine
		for _, r := range daily {
			if r.OpenTime < start {
				if t.id == "TX_NIGHT" {
					prefix = append(prefix, BinanceKLine{OpenTime: r.OpenTime, Open: r.Open, High: r.High, Low: r.Low, Close: r.Close, Volume: r.Volume})
					times[r.OpenTime] = true
				}
			} else if !times[r.OpenTime] {
				return fmt.Errorf("缺少日盤對照日期 %d", r.OpenTime)
			}
		}
		if len(times) < t.minBars {
			return fmt.Errorf("日線不足 %d 筆", len(times))
		}
		old, err := nightHistory(tx, t.id)
		if err != nil {
			return err
		}
		if !reflect.DeepEqual(old, before) {
			return errors.New("下載期間行情已變動")
		}
		for _, r := range old {
			if r.Source != DataSourceTAIFEX || r.InstrumentID != t.id || r.Symbol != t.id || !times[r.OpenTime] {
				return fmt.Errorf("舊行情來源不符或缺少日期 %d", r.OpenTime)
			}
		}
		all := append(prefix, rows...)
		// 已驗證舊日期皆涵蓋，原地更新保留既有 ID，全程無需清空行情。
		writer := &Service{db: tx, now: s.now}
		n, err := writer.upsertKLines(ctx, t.id, DataSourceTAIFEX, t.id, "1d", all)
		if err != nil {
			return err
		}
		if n != int64(len(all)) {
			return errors.New("寫入筆數不符")
		}
		req := ImportRequest{InstrumentID: t.id, DataSource: DataSourceTAIFEX, Symbol: t.id, Interval: "1d", StartTimeMs: all[0].OpenTime, EndTimeMs: end}
		result := ImportResult{FetchedBars: len(all), StoredBars: n, FirstOpenMs: req.StartTimeMs, LastOpenMs: all[len(all)-1].OpenTime}
		if _, err := writer.recordDatasetMetadata(ctx, req, result, datasetBounds{}); err != nil {
			return err
		}
		if err := writer.syncDatasetSummaryMetadata(ctx, t.id, DataSourceTAIFEX, t.id, "1d"); err != nil {
			return err
		}
		starts := map[string]int64{}
		if len(inst.AvailableStartMs) > 0 {
			if err := json.Unmarshal(inst.AvailableStartMs, &starts); err != nil {
				return err
			}
			if starts == nil {
				return errors.New("可用日期格式錯誤")
			}
		}
		starts["1d"] = req.StartTimeMs
		updated := tx.Model(&inst).Where("display_name = ?", oldName).Updates(map[string]any{"display_name": t.newName, "available_start_ms": availableStartMsJSON(starts)})
		if updated.Error != nil {
			return updated.Error
		}
		if updated.RowsAffected != 1 {
			return errors.New("標的已變動")
		}
		return ctx.Err()
	})
}

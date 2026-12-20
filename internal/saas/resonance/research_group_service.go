package resonance

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"

	saasstore "quantsaas/internal/saas/store"

	"gorm.io/gorm"
)

var researchGroupSeedMu sync.Mutex

type ResearchGroupItemDTO struct {
	InstrumentID string `json:"instrument_id"`
	Symbol       string `json:"symbol"`
	DisplayName  string `json:"display_name"`
	BarCount     int    `json:"bar_count"`
}

type ResearchGroupDTO struct {
	ID        uint                   `json:"id"`
	Name      string                 `json:"name"`
	IsDefault bool                   `json:"is_default"`
	Items     []ResearchGroupItemDTO `json:"items"`
}

type ResearchGroupSaveRequest struct {
	Name          string   `json:"name"`
	InstrumentIDs []string `json:"instrument_ids"`
}

var defaultPrimaryInstruments = []string{
	"QQQ",
	"SPY",
	"SOX",
	"TWII",
	"TX_DAY",
	"0050.TW",
	"GC=F",
}

func (s *Service) ensureDefaultResearchGroup(ctx context.Context, userID uint) error {
	researchGroupSeedMu.Lock()
	defer researchGroupSeedMu.Unlock()

	var count int64
	if err := s.db.WithContext(ctx).
		Model(&saasstore.ResearchWatchlistGroup{}).
		Where("owner_user_id = ?", userID).
		Count(&count).Error; err != nil {
		return err
	}
	if count > 0 {
		return nil
	}
	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		group := saasstore.ResearchWatchlistGroup{
			OwnerUserID: userID,
			Name:        "主要標的",
			IsDefault:   true,
			SortOrder:   0,
		}
		if err := tx.Create(&group).Error; err != nil {
			return err
		}
		for idx, instID := range defaultPrimaryInstruments {
			item := saasstore.ResearchWatchlistItem{
				GroupID:      group.ID,
				OwnerUserID:  userID,
				InstrumentID: instID,
				SortOrder:    idx,
			}
			if err := tx.Create(&item).Error; err != nil {
				return err
			}
		}
		return nil
	})
}

func (s *Service) resolveInstrumentItems(ctx context.Context, instrumentIDs []string) []ResearchGroupItemDTO {
	out := make([]ResearchGroupItemDTO, 0, len(instrumentIDs))
	if len(instrumentIDs) == 0 {
		return out
	}

	type instRow struct {
		ID          string
		Symbol      string
		DisplayName string
	}
	var insts []instRow
	_ = s.db.WithContext(ctx).
		Table("research_instruments").
		Select("id, symbol, display_name").
		Where("id IN ? OR symbol IN ?", instrumentIDs, instrumentIDs).
		Scan(&insts).Error

	byID := make(map[string]instRow, len(insts))
	bySym := make(map[string]instRow, len(insts))
	symbols := make([]string, 0, len(insts)+len(instrumentIDs))
	symbols = append(symbols, instrumentIDs...)
	for _, r := range insts {
		byID[r.ID] = r
		if r.Symbol != "" {
			bySym[r.Symbol] = r
			symbols = append(symbols, r.Symbol)
		}
	}

	type metaCountRow struct {
		InstrumentID string
		Symbol       string
		BarCount     int
	}
	var metaRows []metaCountRow
	_ = s.db.WithContext(ctx).
		Table("dataset_metadata").
		Select("instrument_id, symbol, bar_count").
		Where("interval = '1d' AND (instrument_id IN ? OR symbol IN ?)", instrumentIDs, symbols).
		Scan(&metaRows).Error

	metaBarByID := make(map[string]int, len(metaRows))
	metaBarBySym := make(map[string]int, len(metaRows))
	for _, mr := range metaRows {
		if mr.InstrumentID != "" && mr.BarCount > metaBarByID[mr.InstrumentID] {
			metaBarByID[mr.InstrumentID] = mr.BarCount
		}
		if mr.Symbol != "" && mr.BarCount > metaBarBySym[mr.Symbol] {
			metaBarBySym[mr.Symbol] = mr.BarCount
		}
	}

	for _, rawID := range instrumentIDs {
		id := strings.TrimSpace(rawID)
		if id == "" {
			continue
		}
		sym := id
		disp := id
		if r, ok := byID[id]; ok {
			if r.Symbol != "" {
				sym = r.Symbol
			}
			if r.DisplayName != "" {
				disp = r.DisplayName
			}
		} else if r, ok := bySym[id]; ok {
			if r.Symbol != "" {
				sym = r.Symbol
			}
			if r.DisplayName != "" {
				disp = r.DisplayName
			}
		}

		barCount := metaBarByID[id]
		if barCount == 0 && sym != "" {
			barCount = metaBarBySym[sym]
		}
		if barCount == 0 {
			_ = s.db.WithContext(ctx).
				Raw("SELECT COUNT(*) FROM k_lines WHERE instrument_id = ? AND interval = '1d'", id).
				Scan(&barCount).Error
			if barCount == 0 && sym != "" && sym != id {
				_ = s.db.WithContext(ctx).
					Raw("SELECT COUNT(*) FROM k_lines WHERE symbol = ? AND interval = '1d'", sym).
					Scan(&barCount).Error
			}
		}

		out = append(out, ResearchGroupItemDTO{
			InstrumentID: id,
			Symbol:       sym,
			DisplayName:  disp,
			BarCount:     barCount,
		})
	}
	return out
}

func (s *Service) ListResearchGroups(ctx context.Context, userID uint) ([]ResearchGroupDTO, error) {
	if err := s.ensureDefaultResearchGroup(ctx, userID); err != nil {
		return nil, err
	}
	var groups []saasstore.ResearchWatchlistGroup
	if err := s.db.WithContext(ctx).
		Where("owner_user_id = ?", userID).
		Order("is_default DESC, sort_order ASC, id ASC").
		Find(&groups).Error; err != nil {
		return nil, err
	}
	out := make([]ResearchGroupDTO, 0, len(groups))
	for _, g := range groups {
		var items []saasstore.ResearchWatchlistItem
		_ = s.db.WithContext(ctx).
			Where("group_id = ? AND owner_user_id = ?", g.ID, userID).
			Order("sort_order ASC, id ASC").
			Find(&items).Error
		ids := make([]string, 0, len(items))
		for _, it := range items {
			ids = append(ids, it.InstrumentID)
		}
		out = append(out, ResearchGroupDTO{
			ID:        g.ID,
			Name:      g.Name,
			IsDefault: g.IsDefault,
			Items:     s.resolveInstrumentItems(ctx, ids),
		})
	}
	return out, nil
}

func (s *Service) resolveGroupForCoverage(ctx context.Context, userID uint, groupID uint) (*ResearchGroupDTO, error) {
	groups, err := s.ListResearchGroups(ctx, userID)
	if err != nil {
		return nil, err
	}
	if len(groups) == 0 {
		return &ResearchGroupDTO{Name: "主要標的", IsDefault: true}, nil
	}
	if groupID > 0 {
		for i := range groups {
			if groups[i].ID == groupID {
				return &groups[i], nil
			}
		}
	}
	for i := range groups {
		if groups[i].IsDefault {
			return &groups[i], nil
		}
	}
	return &groups[0], nil
}

func dedupeInstrumentIDs(ids []string) []string {
	seen := make(map[string]struct{}, len(ids))
	out := make([]string, 0, len(ids))
	for _, raw := range ids {
		id := strings.TrimSpace(raw)
		if id == "" {
			continue
		}
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		out = append(out, id)
	}
	return out
}

func (s *Service) CreateResearchGroup(ctx context.Context, userID uint, req ResearchGroupSaveRequest) (*ResearchGroupDTO, error) {
	if err := s.ensureDefaultResearchGroup(ctx, userID); err != nil {
		return nil, err
	}
	name := strings.TrimSpace(req.Name)
	if name == "" {
		return nil, errors.New("分組名稱不可為空")
	}
	var maxOrder int
	_ = s.db.WithContext(ctx).
		Model(&saasstore.ResearchWatchlistGroup{}).
		Where("owner_user_id = ?", userID).
		Select("COALESCE(MAX(sort_order), 0)").
		Scan(&maxOrder).Error

	group := saasstore.ResearchWatchlistGroup{
		OwnerUserID: userID,
		Name:        name,
		IsDefault:   false,
		SortOrder:   maxOrder + 1,
	}
	if err := s.db.WithContext(ctx).Create(&group).Error; err != nil {
		return nil, err
	}
	ids := dedupeInstrumentIDs(req.InstrumentIDs)
	for idx, instID := range ids {
		_ = s.db.WithContext(ctx).Create(&saasstore.ResearchWatchlistItem{
			GroupID:      group.ID,
			OwnerUserID:  userID,
			InstrumentID: instID,
			SortOrder:    idx,
		}).Error
	}
	return s.resolveGroupForCoverage(ctx, userID, group.ID)
}

func (s *Service) UpdateResearchGroup(ctx context.Context, userID uint, groupID uint, req ResearchGroupSaveRequest) (*ResearchGroupDTO, error) {
	var group saasstore.ResearchWatchlistGroup
	if err := s.db.WithContext(ctx).
		Where("id = ? AND owner_user_id = ?", groupID, userID).
		First(&group).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, fmt.Errorf("找不到分組 #%d", groupID)
		}
		return nil, err
	}
	if name := strings.TrimSpace(req.Name); name != "" {
		group.Name = name
		if err := s.db.WithContext(ctx).Save(&group).Error; err != nil {
			return nil, err
		}
	}
	if req.InstrumentIDs != nil {
		ids := dedupeInstrumentIDs(req.InstrumentIDs)
		if err := s.db.WithContext(ctx).
			Where("group_id = ? AND owner_user_id = ?", group.ID, userID).
			Delete(&saasstore.ResearchWatchlistItem{}).Error; err != nil {
			return nil, err
		}
		for idx, instID := range ids {
			if err := s.db.WithContext(ctx).Create(&saasstore.ResearchWatchlistItem{
				GroupID:      group.ID,
				OwnerUserID:  userID,
				InstrumentID: instID,
				SortOrder:    idx,
			}).Error; err != nil {
				return nil, err
			}
		}
	}
	return s.resolveGroupForCoverage(ctx, userID, group.ID)
}

func (s *Service) DeleteResearchGroup(ctx context.Context, userID uint, groupID uint) error {
	var group saasstore.ResearchWatchlistGroup
	if err := s.db.WithContext(ctx).
		Where("id = ? AND owner_user_id = ?", groupID, userID).
		First(&group).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return fmt.Errorf("找不到分組 #%d", groupID)
		}
		return err
	}
	if group.IsDefault {
		return errors.New("預設「主要標的」分組不可刪除（可自由增減內容標的）")
	}
	if err := s.db.WithContext(ctx).
		Where("group_id = ? AND owner_user_id = ?", group.ID, userID).
		Delete(&saasstore.ResearchWatchlistItem{}).Error; err != nil {
		return err
	}
	return s.db.WithContext(ctx).Delete(&group).Error
}

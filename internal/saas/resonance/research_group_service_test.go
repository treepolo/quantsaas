package resonance

import (
	"context"
	"testing"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	saasstore "quantsaas/internal/saas/store"
)

func TestResearchGroupsAndMultiStateCoverage(t *testing.T) {
	gdb, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	if err := saasstore.AutoMigrate(gdb); err != nil {
		t.Fatalf("automigrate: %v", err)
	}
	svc := NewService(gdb, nil)
	ctx := context.Background()
	const uid uint = 1

	groups, err := svc.ListResearchGroups(ctx, uid)
	if err != nil {
		t.Fatalf("ListResearchGroups: %v", err)
	}
	if len(groups) != 1 || groups[0].Name != "主要標的" || !groups[0].IsDefault {
		t.Fatalf("expected default 主要標的 group, got %+v", groups)
	}
	if len(groups[0].Items) != 7 {
		t.Fatalf("expected 7 default items, got %d", len(groups[0].Items))
	}

	semi, err := svc.CreateResearchGroup(ctx, uid, ResearchGroupSaveRequest{
		Name:          "半導體指數",
		InstrumentIDs: []string{"SOX", "SOXX", "SOXQ"},
	})
	if err != nil {
		t.Fatalf("CreateResearchGroup: %v", err)
	}
	if semi.Name != "半導體指數" || len(semi.Items) != 3 {
		t.Fatalf("unexpected custom group: %+v", semi)
	}

	cov, err := svc.FactorResearchCoverage(ctx, uid, semi.ID)
	if err != nil {
		t.Fatalf("FactorResearchCoverage: %v", err)
	}
	if cov.GroupID != semi.ID || cov.GroupName != "半導體指數" || len(cov.Items) != 3 {
		t.Fatalf("unexpected factor coverage group: %+v", cov)
	}

	dynCov, err := svc.FactorDynamicCoverage(ctx, uid, groups[0].ID, "all")
	if err != nil {
		t.Fatalf("FactorDynamicCoverage: %v", err)
	}
	if dynCov.GroupID != groups[0].ID || dynCov.StateMode != "all" || len(dynCov.Items) != 7 {
		t.Fatalf("unexpected dynamic coverage: %+v", dynCov)
	}

	if err := svc.DeleteResearchGroup(ctx, uid, semi.ID); err != nil {
		t.Fatalf("DeleteResearchGroup: %v", err)
	}
	groupsAfter, err := svc.ListResearchGroups(ctx, uid)
	if err != nil {
		t.Fatalf("ListResearchGroups after delete: %v", err)
	}
	if len(groupsAfter) != 1 || len(groupsAfter[0].Items) != 7 {
		t.Fatalf("expected default group intact after delete, got %+v", groupsAfter)
	}
}

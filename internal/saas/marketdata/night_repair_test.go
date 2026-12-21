package marketdata

import (
	"context"
	"errors"
	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	"net/http"
	saasstore "quantsaas/internal/saas/store"
	"testing"
	"time"
)

type offlineNight struct{}

func (offlineNight) RoundTrip(*http.Request) (*http.Response, error) {
	return nil, errors.New("offline")
}

func TestNightRepairRollbackAndCoverage(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(err)
	conn, err := db.DB()
	must(err)
	defer conn.Close()
	conn.SetMaxOpenConns(1)
	must(db.AutoMigrate(&saasstore.ResearchInstrument{}, &saasstore.KLine{}, &saasstore.DatasetMetadata{}))
	target := nightRepair{"TX_NIGHT", "日夜盤", 3, time.Date(2017, 5, 15, 0, 0, 0, 0, time.UTC)}
	id := target.id
	const day = 86400000
	start := target.start.UnixMilli()
	end := start + 2*day
	svc := &Service{db: db, now: func() time.Time { return time.UnixMilli(end) }, yahooClient: NewYahooClient(DefaultYahooBaseURL)}
	svc.yahooClient.HTTPClient = &http.Client{Transport: offlineNight{}}
	must(db.Create(&saasstore.ResearchInstrument{ID: id, Symbol: id, DataSource: DataSourceTAIFEX, DisplayName: "獨立夜盤"}).Error)
	bar := func(i int64) BinanceKLine {
		return BinanceKLine{OpenTime: start + i*day, Open: 10, High: 12, Low: 9, Close: 11}
	}
	old := bar(1)
	old.Close = 10
	ctx := context.Background()
	_, err = svc.upsertKLines(ctx, id, DataSourceTAIFEX, id, "1d", []BinanceKLine{old})
	must(err)
	_, err = svc.upsertKLines(ctx, "TX_DAY", DataSourceTAIFEX, "TX_DAY", "1d", []BinanceKLine{bar(-1), bar(0), bar(2)})
	must(err)
	check := func(err error) {
		t.Helper()
		if err == nil {
			t.Fatal("expected failure")
		}
		var rows []saasstore.KLine
		must(db.Where("symbol = ?", id).Find(&rows).Error)
		var inst saasstore.ResearchInstrument
		must(db.Where("id = ?", id).Take(&inst).Error)
		var count int64
		must(db.Model(&saasstore.DatasetMetadata{}).Count(&count).Error)
		if count != 0 || len(rows) != 1 || rows[0].Close != 10 || rows[0].OpenTime != old.OpenTime || inst.DisplayName != "獨立夜盤" {
			t.Fatalf("partial update %v %+v %+v", count, rows, inst)
		}
	}
	check(svc.repairNight(ctx, target))
	valid := []BinanceKLine{bar(0), bar(1), bar(2)}
	before, err := nightHistory(db, id)
	must(err)
	install := func(rows []BinanceKLine) error {
		return svc.installNight(ctx, target, rows, end, "獨立夜盤", before)
	}
	for _, bad := range [][]BinanceKLine{nil, {bar(0), bar(2)}, valid[:2], valid[1:], {bar(0), bar(1), bar(1), bar(2)}, {{OpenTime: start}, bar(1), bar(2)}} {
		check(install(bad))
	}
	check(svc.installNight(ctx, target, valid, end, "獨立夜盤", nil))
	check(svc.installNight(ctx, target, valid, end+56*day, "獨立夜盤", before))
	canceled, cancel := context.WithCancel(ctx)
	cancel()
	check(svc.installNight(canceled, target, valid, end, "獨立夜盤", before))
	must(db.Exec("CREATE TRIGGER stop_name BEFORE UPDATE ON research_instruments BEGIN SELECT RAISE(ABORT,'interrupted'); END").Error)
	check(install(valid))
	must(db.Exec("DROP TRIGGER stop_name").Error)
	must(install(valid))
	var meta saasstore.DatasetMetadata
	must(db.Take(&meta).Error)
	if meta.BarCount != 4 || meta.FirstOpenMs != start-day || meta.LastOpenMs != end || !meta.FullCoverage {
		t.Fatalf("metadata %+v", meta)
	}
	var changed saasstore.KLine
	must(db.Where("symbol = ? AND open_time = ?", id, old.OpenTime).Take(&changed).Error)
	if changed.Close != 11 {
		t.Fatal("correction not applied")
	}
	must(svc.repairNight(ctx, target))
}

package api

import (
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	r "quantsaas/internal/saas/reversal"
	"quantsaas/internal/saas/store"
)

// Explicit opt-in after the local CLI has verified the owner and source.
// Exercise the deployed API contract against sealed inputs and a private
// in-memory queue. Never open the application database or change an archive.
func TestUniverseReverseLocalArchive(t *testing.T) {
	hash := os.Getenv("QUANT_TEST_TW_REVERSE")
	if hash == "" {
		t.Skip("requires the signed local training archive")
	}
	if !r.ManifestID(hash) {
		t.Fatal("bad archive id")
	}
	t.Chdir(filepath.Join("..", "..", ".."))
	db, e := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if e != nil {
		t.Fatal(e)
	}
	sql, _ := db.DB()
	defer sql.Close()
	sql.SetMaxOpenConns(1)
	if e = db.AutoMigrate(&store.UniverseRun{}, &store.UniverseResult{}, &store.UniverseNote{}); e != nil {
		t.Fatal(e)
	}
	parent := store.UniverseRun{ID: 1, Owner: 1, Kind: "segments", Version: universeVersion, Digest: r.Digest, Status: "completed", Done: r.Stocks, Total: r.Stocks, Input: []byte(fmt.Sprintf("{\"Source\":%q}", r.Source))}
	if e = db.Create(&parent).Error; e != nil {
		t.Fatal(e)
	}
	q := &universeQueue{db: db, builders: universeBuilders(db), active: true, feeds: [2]bool{true, true}, watch: func(uint) func(string, int, int) { return func(string, int, int) {} }}
	owner := uint(1)
	router := gin.New()
	router.Use(func(c *gin.Context) { c.Set("user_id", owner); c.Next() }, contestLab)
	routerPath := "/api/v1/lab/universe"
	q.routes(router.Group(routerPath))
	call := func(path, body string, code int, dst any) {
		t.Helper()
		method := "GET"
		if body != "" {
			method = "POST"
		}
		w := httptest.NewRecorder()
		router.ServeHTTP(w, httptest.NewRequest(method, routerPath+path, strings.NewReader(body)))
		if w.Code != code {
			t.Fatalf("%s HTTP %d %.90s", path, w.Code, w.Body.String())
		}
		if dst != nil {
			if e = json.Unmarshal(w.Body.Bytes(), dst); e != nil {
				t.Fatal(path, e)
			}
		}
	}
	req := fmt.Sprintf("{\"kind\":\"reverse\",\"input\":{\"Run\":1,\"Archive\":%q}}", hash)
	var a estimateView
	call("/estimate", req, 200, &a)
	if a.ID != 2 || a.Total != 39 || a.Space != 6860740 || a.Role != "train" || a.Symbols != r.Stocks {
		t.Fatal("estimate")
	}
	call("/runs/2/start", "{}", 200, nil)
	call("/runs/2/pause", "{}", 200, nil)
	call("/runs/2/resume", "{}", 200, nil)
	q.drain()
	var summary struct {
		Reverse r.Coverage
		Run     store.UniverseRun
		States  map[string]int
	}
	call("/runs/2/summary?members=1", "", 200, &summary)
	if summary.States["valid"] != 39 || summary.Run.Status != "completed" || summary.Reverse.Archive != hash || summary.Reverse.Cells != r.Cells {
		t.Fatalf("incomplete %s %s %d", summary.Run.Status, summary.Run.Message, summary.Run.Done)
	}
	path := "/runs/2/reverse?view="
	var first r.Case
	for k, col := range []int{495, 0, 492, 503, r.ID(33, 0, 2, 3, 0), r.ID(34, 0, 12, 26, 0), r.ID(35, 0, 12, 26, 9), r.ID(36, 0, 239, 240, 239), r.Columns - 1} {
		var a r.Detail
		call(fmt.Sprintf("%scolumn&column=%d&role=%d&way=%d", path, col, k%3, k%2), "", 200, &a)
		if a.Feature.Column != col || a.Background.N == 0 || !a.Probe.Valid() {
			t.Fatal("column", col)
		}
		if k == 0 {
			if len(a.Cases) == 0 || a.Counter == nil {
				t.Fatal("evidence")
			}
			first = a.Cases[0]
		}
	}
	var trace r.Trace
	call(path+"trace&column=495&symbol="+first.Symbol+"&date="+first.Signal, "", 200, &trace)
	if len(trace.Positions) != 24 || trace.Total == 0 {
		t.Fatal("trace")
	}
	found := false
	for _, p := range trace.Positions {
		if p.Offset == 0 && p.Trigger == 1 {
			found = true
		}
	}
	if !found {
		t.Fatal("forward trigger")
	}
	var m r.Matched
	key := path + "match&symbol=" + first.Symbol + "&date=" + first.Signal
	call(key+"&family=9&limit=200", "", 200, &m)
	found = false
	for _, f := range m.Rows {
		if f.Column == 495 {
			found = true
		}
	}
	if !found || !m.NextKnown || m.Next&1 == 0 {
		t.Fatal("inverse")
	}
	total := 0
	for _, g := range m.Count {
		for _, v := range g {
			total += v
		}
	}
	if total != r.Columns {
		t.Fatal(total)
	}
	call(key+"&from=25000", "", 200, nil)
	owner = 2
	call(key, "", 404, nil)
	owner = 1
	call(path+"trace&column=495&symbol="+first.Symbol+"&date=2018-01-02", "", 400, nil)
	call(path+"match&symbol="+first.Symbol+"&date=2017-12-31", "", 400, nil)
	call(path+"family&family=36", "", 200, nil)
	call(path+"scale&n=240", "", 200, nil)
	call(path+"stalls&days=20&level=5", "", 200, nil)
	var val store.UniverseResult
	if db.Where("run_id=? AND step=?", 2, r.Families).First(&val).Error != nil || r.Hash(val.Detail) != os.Getenv("QUANT_TEST_TW_WINDOW_SHA") {
		t.Fatalf("control checksum %s", r.Hash(val.Detail))
	}
}

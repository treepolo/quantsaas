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
	s "quantsaas/internal/saas/structures"
	u "quantsaas/internal/universe/structure"
)

func exampleLibrary(t *testing.T) string {
	folder := filepath.Join(s.Dir, "library")
	if e := os.MkdirAll(folder, 0700); e != nil {
		t.Fatal(e)
	}
	save := func(x any) string {
		b, e := json.Marshal(x)
		if e != nil {
			t.Fatal(e)
		}
		k := r.Hash(b)
		if e = os.WriteFile(filepath.Join(folder, k+".json"), b, 0600); e != nil {
			t.Fatal(e)
		}
		return k
	}
	c := s.Coverage{From: s.Epoch, To: s.End, Origin: s.Origin, Archive: s.Archive, Edition: s.Version, Stocks: r.Stocks, Quotes: r.Quoted, Spans: 27992, Groups: 5714, Rules: 1, Tests: 1}
	article := s.Article{Title: "study", Findings: []s.Finding{{Title: "evidence"}}, Lineage: []s.Meta{{Round: "ex", Coverage: c}}}
	demo := u.Rule{ID: "a", Family: "dummy", Name: "test", Parent: "example", Idea: "none", Prediction: "none", Falsifier: "none", Scope: "price", Enter: "0", Leave: "0", Horizon: 10}
	v := s.Result{ID: "a", Stocks: r.Stocks, Setting: "原設定", Catch: s.Capture{Spans: 27992, Groups: 5714}}
	v.Total.Observations.Eligible = r.Quoted
	v.Years[0] = v.Total
	d := s.Sheet{Label: "ex", Item: s.Item{Rule: demo, Result: v}, Match: s.Timing{ID: "a"}, Notes: article.Findings}
	l := s.Library{Source: s.Digest{Coverage: c, Run: 2, Rounds: 1, Directions: 1, Periods: 239, Evidence: s.Archive, Basis: save(article)}, Rules: []s.Reference{{ID: "a", Hash: save(d)}}}
	return save(l)
}
func exerciseLibrary(t *testing.T, key string) {
	// The full archive includes one row for every ordered pair of rules.
	// Keep the isolated copy on disk so its size does not set the test heap.
	db, e := gorm.Open(sqlite.Open(filepath.Join(t.TempDir(), "structure.sqlite")), &gorm.Config{})
	if e != nil {
		t.Fatal(e)
	}
	sql, _ := db.DB()
	defer sql.Close()
	sql.SetMaxOpenConns(1)
	if e = db.AutoMigrate(&store.UniverseRun{}, &store.UniverseResult{}, &store.UniverseNote{}); e != nil {
		t.Fatal(e)
	}
	first := store.UniverseRun{ID: 1, Owner: 1, Kind: "segments", Version: universeVersion, Digest: r.Digest, Status: "completed", Done: r.Stocks, Total: r.Stocks, Input: []byte(fmt.Sprintf("{\"Source\":%q}", r.Source))}
	second := store.UniverseRun{ID: 2, Owner: 1, Kind: "reverse", Version: universeVersion, Digest: s.Origin, Status: "completed", Done: r.Results, Total: r.Results, Input: []byte(fmt.Sprintf("{\"Run\":1,\"Archive\":%q}", s.Archive))}
	if e = db.Create(&[]store.UniverseRun{first, second}).Error; e != nil {
		t.Fatal(e)
	}
	q := &universeQueue{db: db, builders: universeBuilders(db), active: true, feeds: [2]bool{true, true}, watch: func(uint) func(string, int, int) { return func(string, int, int) {} }}
	owner := uint(1)
	router := gin.New()
	router.Use(func(c *gin.Context) { c.Set("user_id", owner); c.Next() }, contestLab)
	route := "/api/v1/lab/universe"
	q.routes(router.Group(route))
	call := func(path, body string, code int, dst any) {
		t.Helper()
		method := "GET"
		if body != "" {
			method = "POST"
		}
		w := httptest.NewRecorder()
		router.ServeHTTP(w, httptest.NewRequest(method, route+path, strings.NewReader(body)))
		if w.Code != code {
			t.Fatalf("%s HTTP %d want %d", path, w.Code, code)
		}
		if dst != nil {
			if e := json.Unmarshal(w.Body.Bytes(), dst); e != nil {
				t.Fatal(e)
			}
		}
	}
	req := fmt.Sprintf("{\"kind\":\"structure\",\"input\":{\"Run\":2,\"Archive\":%q}}", key)
	for _, arg := range []string{strings.Replace(req, "2,", "1,", 1), strings.Replace(req, key, "../x", 1), strings.Replace(req, key, strings.Repeat("b", 64), 1), req[:len(req)-2] + ",\"End\":\"2026-01-01\"}}", req[:len(req)-2] + ",\"Price\":10}}"} {
		call("/estimate", arg, 422, nil)
	}
	owner = 2
	call("/estimate", req, 422, nil)
	owner = 1
	var head estimateView
	call("/estimate", req, 200, &head)
	if head.ID != 3 || head.Total < 2 || head.Role != "train" || head.Symbols != r.Stocks || head.Start != s.Epoch || head.End != s.End {
		t.Fatal("bad coverage")
	}
	v := "/runs/3/structure"
	call(v, "", 409, nil)
	call("/runs/3/start", "{}", 200, nil)
	call("/runs/3/pause", "{}", 200, nil)
	call("/runs/3/resume", "{}", 200, nil)
	q.drain()
	var state struct {
		Run       store.UniverseRun
		Structure s.Digest
	}
	call("/runs/3/summary", "", 200, &state)
	if state.Run.Status != "completed" || state.Run.Done != head.Total || state.Structure.ArchiveID != key || state.Structure.Rules != head.Total-1 {
		t.Fatalf("bad result: %s / %d", state.Run.Status, state.Run.Done)
	}
	call("/estimate", req, 200, &head)
	if head.ID != 3 {
		t.Fatal("duplicate")
	}
	for _, sub := range []string{"", "?view=sources", "?step=1", "?step=1&view=rule", "?step=1&view=nearby", "?step=1&view=pairs"} {
		call(v+sub, "", 200, nil)
	}
	for _, sub := range []string{"?view=rule", "?step=-1", "?end=2021-01-01", "?view=wrong", "?limit=300", "?step=1&step=1", "?axis=-1", "?step=1&view=scale&axis=99"} {
		call(v+sub, "", 400, nil)
	}
	var b u.Rule
	call(v+"?step=1&view=rule", "", 200, &b)
	if b.ID == "" {
		t.Fatal("blank")
	}
	call("/runs/3/results?detail=1&limit=1&offset=1", "", 200, nil)
	owner = 2
	call(v, "", 404, nil)
	owner = 1
	if e := db.Model(&store.UniverseRun{}).Where("id=?", 2).Update("status", "paused").Error; e != nil {
		t.Fatal(e)
	}
	call("/estimate", req, 422, nil)
	call(v, "", 409, nil)
}
func TestUniverseStructure(t *testing.T) {
	t.Chdir(t.TempDir())
	exerciseLibrary(t, exampleLibrary(t))
}
func TestUniverseStructureLocal(t *testing.T) {
	hash := os.Getenv("TEST_TW_STRUCTURE")
	if hash == "" {
		t.Skip("needs verified training study")
	}
	t.Chdir(filepath.Join("..", "..", ".."))
	exerciseLibrary(t, hash)
}

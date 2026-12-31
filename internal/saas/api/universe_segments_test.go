package api

import (
	"crypto/sha256"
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

	train "quantsaas/internal/saas/contesttrain"
	"quantsaas/internal/saas/store"
)

func TestUniverseSegments(t *testing.T) {
	t.Chdir(t.TempDir())
	dir := filepath.Join(train.Root, "1")
	if e := os.MkdirAll(dir, 0700); e != nil {
		t.Fatal(e)
	}
	save := func(v any) string {
		b, e := json.Marshal(v)
		if e != nil {
			t.Fatal(e)
		}
		h := fmt.Sprintf("%x", sha256.Sum256(b))
		if e = os.WriteFile(filepath.Join(dir, h+".json"), b, 0600); e != nil {
			t.Fatal(e)
		}
		return h
	}
	cal := []string{"2012-12-28", "2013-01-02", "2013-01-03", "2013-01-04", "2013-01-07", "2013-01-08", "2013-01-09", "2013-01-10"}
	ix := train.Index{Calendar: cal, Edition: train.Edition}
	for _, symbol := range []string{"1111", "2222", "3333"} {
		st := train.Stock{Symbol: symbol}
		for i := range cal {
			v := 100.
			if i == 0 {
				v = 5
			}
			if i > 1 && symbol == "1111" {
				v = 150
			}
			if symbol == "3333" {
				v = 0
			}
			st.Bars = append(st.Bars, train.Bar{I: i, Market: "twse", O: v, H: v, L: v, C: v})
		}
		ix.Members = append(ix.Members, train.Entry{Symbol: symbol, Hash: save(st)})
	}
	hash := save(ix)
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
	q := &universeQueue{db: db, active: true, feeds: [2]bool{true, true}, builders: universeBuilders(db), watch: func(uint) func(string, int, int) { return func(string, int, int) {} }}
	owner := uint(1)
	router := gin.New()
	router.Use(func(c *gin.Context) { c.Set("user_id", owner); c.Next() })
	q.routes(router.Group("/lab/universe"))
	call := func(path, body string, code int) string {
		method := "GET"
		if body != "" {
			method = "POST"
		}
		w := httptest.NewRecorder()
		router.ServeHTTP(w, httptest.NewRequest(method, "/lab/universe"+path, strings.NewReader(body)))
		if w.Code != code {
			t.Fatalf("%s %d %.220s", path, w.Code, w.Body.String())
		}
		return w.Body.String()
	}
	req := func(hash string) string { return fmt.Sprintf(`{"kind":"segments","input":{"Source":%q}}`, hash) }
	for _, key := range []string{"Role", "Start", "End", "Symbols", "Path"} {
		call("/estimate", strings.Replace(req(hash), `"Source"`, `"`+key+`":"override","Source"`, 1), 422)
	}
	ix.Calendar[len(cal)-1] = "2018-01-02"
	call("/estimate", req(save(ix)), 422)
	ix.Calendar[len(cal)-1] = "2021-01-01"
	call("/estimate", req(save(ix)), 422)
	owner = 2
	call("/estimate", req(hash), 422)
	owner = 1
	if r := call("/estimate", req(hash), 200); !strings.Contains(r, `"Symbols":3`) || !strings.Contains(r, `"Role":"train"`) {
		t.Fatal(r)
	}
	call("/runs/1/start", "{}", 200)
	call("/runs/1/pause", "{}", 200)
	call("/runs/1/resume", "{}", 200)
	q.drain()
	get := func(tail string) string { return call("/runs/1/"+tail, "", 200) }
	s := get("summary?members=1")
	var totals struct {
		Segments segmentTotals
		Members  map[string]int
	}
	if json.Unmarshal([]byte(s), &totals) != nil || totals.Segments.Stocks != 3 || totals.Segments.WithRallies != 1 || totals.Segments.WithPauses != 1 || totals.Segments.Observed != 14 || totals.Segments.Unquoted != 7 || totals.Members["2222"] != 1 || strings.Contains(s, `"best"`) {
		t.Fatal(s)
	}
	for tail, want := range map[string]string{
		"results?offset=1&limit=1":               `"Rallies":0`,
		"results?offset=2&limit=1":               `"status":"gap"`,
		"results?offset=0&limit=1&detail=1":      `"Offsets":[-120`,
		"trace/0?view=rallies":                   `"total":1`,
		"trace/0?view=highs&date=2013-01-03":     `"observed":5`,
		"trace/0?view=path&from=2&limit=1":       `"date":"2013-01-04"`,
		"trace/0?view=positions&date=2013-01-03": `"total":24`,
		"trace/0?view=pauses":                    `"days":5`,
		"trace/1?view=path":                      `"total":7`,
		"trace/1?view=flags":                     `"total":1`,
	} {
		if raw := get(tail); !strings.Contains(raw, want) {
			t.Fatalf("%s %.240s", tail, raw)
		}
	}
	call("/runs/1/trace/0?view=positions&date=2018-01-01", "", 400)
	call("/runs/1/trace/0?symbol=2222", "", 404)
	call("/estimate", `{"Kind":"product","Input":{"Run":1,"Candidate":0}}`, 422)
	owner = 2
	call("/runs/1/summary", "", 404)
	call("/runs/1/trace/0", "", 404)
}

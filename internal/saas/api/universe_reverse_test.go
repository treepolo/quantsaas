package api

import (
	"encoding/json"
	"fmt"
	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	"net/http/httptest"
	r "quantsaas/internal/saas/reversal"
	"quantsaas/internal/saas/store"
	"strings"
	"testing"
)

func TestUniverseReverseGuard(t *testing.T) {
	t.Chdir(t.TempDir())
	db, e := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if e != nil {
		t.Fatal(e)
	}
	sql, _ := db.DB()
	defer sql.Close()
	sql.SetMaxOpenConns(1)
	if e = db.AutoMigrate(&store.UniverseRun{}, &store.UniverseResult{}); e != nil {
		t.Fatal(e)
	}
	prev := store.UniverseRun{ID: 1, Kind: "segments", Owner: 1, Digest: r.Digest, Version: universeVersion, Status: "completed", Done: r.Stocks, Total: r.Stocks, Input: []byte(fmt.Sprintf("{\"Source\":%q}", r.Source))}
	arg := fmt.Sprintf("{\"Run\":1,\"Archive\":%q}", strings.Repeat("c", 64))
	second := store.UniverseRun{ID: 2, Owner: 1, Kind: "reverse", Version: universeVersion, Status: "completed", Input: []byte(arg), Digest: "other", Total: r.Results, Done: r.Results}
	if e = db.Create(&[]store.UniverseRun{prev, second}).Error; e != nil {
		t.Fatal(e)
	}
	if _, e := sourceReverse(db, 1, second.Input); e != nil {
		t.Fatal(e)
	}
	for _, z := range []string{strings.Replace(arg, "1,", "2,", 1), arg[:len(arg)-1] + ",\"Start\":\"2021-01-01\"}", arg[:len(arg)-1] + ",\"Path\":\"file\"}", "{}"} {
		if _, e := sourceReverse(db, 1, []byte(z)); e == nil {
			t.Fatal(z)
		}
	}
	if _, e := sourceReverse(db, 2, second.Input); e == nil {
		t.Fatal("account")
	}
	if _, e := buildReverse(db)(1, second.Input); e == nil {
		t.Fatal("missing manifest")
	}
	q := universeQueue{db: db, builders: universeBuilders(db)}
	owner := uint(1)
	router := gin.New()
	router.Use(func(c *gin.Context) { c.Set("user_id", owner); c.Next() }, contestLab)
	q.routes(router.Group("/api/v1/lab/universe"))
	get := func(path string, status int) {
		w := httptest.NewRecorder()
		router.ServeHTTP(w, httptest.NewRequest("GET", "/api/v1/lab/universe/runs/"+path, nil))
		if w.Code != status {
			t.Fatalf("%s %d %.100s", path, w.Code, w.Body.String())
		}
	}
	for _, z := range []string{"?view=match&symbol=2330&date=2018-01-01", "?view=trace&date=2021-01-01&symbol=2330", "?view=trace&date=2026-01-01&symbol=2330", "?start=2014-01-01", "?view=trace&date=2016-01-01&date=2021-01-02", "?view=other", "?view=match&symbol=2330", "?way=2", "?role=-1", "?column=13658139", "?path=..", "?view=scale&n=241"} {
		get("2/reverse"+z, 400)
	}
	get("1/reverse", 404)
	get("2/reverse", 409)
	get("2/reverse?view=match&symbol=2330&date=2016-03-01&from=250000", 409)
	get("2/reverse?view=match&symbol=2330&date=2016-03-01&from=13658140", 400)
	owner = 2
	get("2/reverse", 404)
	owner = 1
	x := reverseTask{coverage: r.Coverage{Stocks: r.Stocks}}
	x.counts.Groups[0] = r.Group{Family: 0, Name: r.Names[0]}
	x.relations.Highs = make([]r.PauseTable, 63)
	x.relations.Highs[1].Days = 5
	x.relations.Highs[1].Level = 1
	x.relations.Scales = make([]r.Scale, 239)
	x.relations.Scales[18].Period = 20
	for _, k := range []int{0, r.Families, r.Families + 1} {
		state, a, b, e := x.Step(k)
		if e != nil {
			t.Fatal(e)
		}
		summary, _ := json.Marshal(a)
		detail, _ := json.Marshal(b)
		if e = db.Create(&store.UniverseResult{RunID: 2, Step: k, Summary: summary, Detail: detail, State: state}).Error; e != nil {
			t.Fatal(e)
		}
	}
	get("2/reverse?view=family&family=0", 200)
	get("2/reverse?view=scale&n=20", 200)
	get("2/reverse?view=stalls&days=5&level=1", 200)
	get("2/reverse?view=stalls&days=2", 400)
	get("2/summary", 200)
	if _, _, _, e := x.Step(r.Results); e == nil {
		t.Fatal("outside")
	}
}

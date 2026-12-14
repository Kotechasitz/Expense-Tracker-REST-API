package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
)

// newTestServer uses a real SQLite file under t.TempDir(). A ":memory:" DB
// would give each pooled connection its own empty database.
func newTestServer(t *testing.T) http.Handler {
	t.Helper()
	dir := t.TempDir()
	db, err := openDB(filepath.Join(dir, "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	// Registered after TempDir, so it runs first: Windows can't delete an open file.
	t.Cleanup(func() { db.Close() })
	return routes(db)
}

func do(t *testing.T, h http.Handler, method, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

// decode reads the body with UseNumber so amounts are compared as exact text, not float64.
func decode(t *testing.T, rec *httptest.ResponseRecorder, v any) {
	t.Helper()
	dec := json.NewDecoder(rec.Body)
	dec.UseNumber()
	if err := dec.Decode(v); err != nil {
		t.Fatalf("decode %q: %v", rec.Body.String(), err)
	}
}

func expectStatus(t *testing.T, rec *httptest.ResponseRecorder, want int) {
	t.Helper()
	if rec.Code != want {
		t.Fatalf("status = %d, want %d; body = %s", rec.Code, want, rec.Body.String())
	}
}

func expectError(t *testing.T, rec *httptest.ResponseRecorder, want int) {
	t.Helper()
	expectStatus(t, rec, want)
	if ct := rec.Header().Get("Content-Type"); ct != "application/json" {
		t.Fatalf("Content-Type = %q", ct)
	}
	var body map[string]string
	decode(t, rec, &body)
	if body["error"] == "" {
		t.Fatalf("expected an error message, got %v", body)
	}
}

// create posts a transaction and returns the decoded response.
func create(t *testing.T, h http.Handler, body string) map[string]any {
	t.Helper()
	rec := do(t, h, "POST", "/transactions", body)
	expectStatus(t, rec, http.StatusCreated)
	var got map[string]any
	decode(t, rec, &got)
	return got
}

func TestCreateAndGet(t *testing.T) {
	h := newTestServer(t)
	got := create(t, h, `{"type":"expense","amount":150.25,"category":"food","note":"lunch","date":"2026-12-01"}`)

	if got["amount"] != json.Number("150.25") || got["type"] != "expense" || got["category"] != "food" ||
		got["note"] != "lunch" || got["date"] != "2026-12-01" || got["created_at"] == "" {
		t.Fatalf("unexpected created object: %v", got)
	}
	id := got["id"].(json.Number).String()

	rec := do(t, h, "GET", "/transactions/"+id, "")
	expectStatus(t, rec, http.StatusOK)
	var fetched map[string]any
	decode(t, rec, &fetched)
	if fetched["amount"] != json.Number("150.25") || fetched["id"] != got["id"] {
		t.Fatalf("unexpected fetched object: %v", fetched)
	}
}

func TestAmountConversion(t *testing.T) {
	h := newTestServer(t)
	cases := map[string]string{
		`150.25`: "150.25",
		`150.2`:  "150.20",
		`100`:    "100.00",
		`0.01`:   "0.01",
		`0.10`:   "0.10",
	}
	for in, want := range cases {
		got := create(t, h, `{"type":"income","amount":`+in+`,"category":"salary","date":"2026-12-01"}`)
		if got["amount"] != json.Number(want) {
			t.Errorf("amount %s -> %v, want %s", in, got["amount"], want)
		}
	}
}

func TestCreateValidation(t *testing.T) {
	h := newTestServer(t)
	cases := map[string]string{
		"bad JSON":          `{"type":`,
		"unknown type":      `{"type":"gift","amount":10,"category":"x","date":"2026-12-01"}`,
		"too many decimals": `{"type":"expense","amount":1.234,"category":"x","date":"2026-12-01"}`,
		"zero amount":       `{"type":"expense","amount":0,"category":"x","date":"2026-12-01"}`,
		"negative amount":   `{"type":"expense","amount":-5,"category":"x","date":"2026-12-01"}`,
		"missing amount":    `{"type":"expense","category":"x","date":"2026-12-01"}`,
		"null amount":       `{"type":"expense","amount":null,"category":"x","date":"2026-12-01"}`,
		"string amount":     `{"type":"expense","amount":"10","category":"x","date":"2026-12-01"}`,
		"exponent amount":   `{"type":"expense","amount":1e2,"category":"x","date":"2026-12-01"}`,
		"missing category":  `{"type":"expense","amount":10,"category":"  ","date":"2026-12-01"}`,
		"bad date format":   `{"type":"expense","amount":10,"category":"x","date":"01/12/2026"}`,
		"impossible date":   `{"type":"expense","amount":10,"category":"x","date":"2026-02-30"}`,
		"missing date":      `{"type":"expense","amount":10,"category":"x"}`,
	}
	for name, body := range cases {
		t.Run(name, func(t *testing.T) {
			expectError(t, do(t, h, "POST", "/transactions", body), http.StatusBadRequest)
		})
	}
}

func TestAmountErrorMessageReachesClient(t *testing.T) {
	h := newTestServer(t)
	rec := do(t, h, "POST", "/transactions", `{"type":"expense","amount":1.234,"category":"x","date":"2026-12-01"}`)
	expectStatus(t, rec, http.StatusBadRequest)
	if !strings.Contains(rec.Body.String(), "at most 2 decimals") {
		t.Fatalf("body = %s, want the amount error message", rec.Body.String())
	}
}

func TestListFiltersAndOrder(t *testing.T) {
	h := newTestServer(t)

	rec := do(t, h, "GET", "/transactions", "")
	expectStatus(t, rec, http.StatusOK)
	if body := strings.TrimSpace(rec.Body.String()); body != "[]" {
		t.Fatalf("empty list body = %s, want []", body)
	}

	create(t, h, `{"type":"expense","amount":10,"category":"food","date":"2026-11-30"}`)
	create(t, h, `{"type":"income","amount":20,"category":"salary","date":"2026-12-05"}`)
	create(t, h, `{"type":"expense","amount":30,"category":"food","date":"2026-12-05"}`)
	create(t, h, `{"type":"expense","amount":40,"category":"rent","date":"2026-12-01"}`)

	amounts := func(path string) []string {
		rec := do(t, h, "GET", path, "")
		expectStatus(t, rec, http.StatusOK)
		var list []map[string]any
		decode(t, rec, &list)
		var out []string
		for _, tx := range list {
			out = append(out, tx["amount"].(json.Number).String())
		}
		return out
	}
	check := func(path string, want ...string) {
		t.Helper()
		if got := amounts(path); strings.Join(got, ",") != strings.Join(want, ",") {
			t.Errorf("%s -> %v, want %v", path, got, want)
		}
	}

	// date desc, then id desc for the same date
	check("/transactions", "30.00", "20.00", "40.00", "10.00")
	check("/transactions?month=2026-12", "30.00", "20.00", "40.00")
	check("/transactions?type=expense", "30.00", "40.00", "10.00")
	check("/transactions?month=2026-12&type=income", "20.00")

	rec = do(t, h, "GET", "/transactions?month=2026-01", "")
	if body := strings.TrimSpace(rec.Body.String()); body != "[]" {
		t.Fatalf("filtered empty list body = %s, want []", body)
	}

	expectError(t, do(t, h, "GET", "/transactions?month=2026-13", ""), http.StatusBadRequest)
	expectError(t, do(t, h, "GET", "/transactions?month=december", ""), http.StatusBadRequest)
	expectError(t, do(t, h, "GET", "/transactions?type=gift", ""), http.StatusBadRequest)
}

func TestGetErrors(t *testing.T) {
	h := newTestServer(t)
	expectError(t, do(t, h, "GET", "/transactions/999", ""), http.StatusNotFound)
	expectError(t, do(t, h, "GET", "/transactions/abc", ""), http.StatusBadRequest)
}

func TestUpdate(t *testing.T) {
	h := newTestServer(t)
	orig := create(t, h, `{"type":"expense","amount":10,"category":"food","note":"old","date":"2026-12-01"}`)
	id := orig["id"].(json.Number).String()

	rec := do(t, h, "PUT", "/transactions/"+id,
		`{"type":"income","amount":99.99,"category":"bonus","date":"2026-12-02"}`)
	expectStatus(t, rec, http.StatusOK)
	var got map[string]any
	decode(t, rec, &got)
	if got["type"] != "income" || got["amount"] != json.Number("99.99") || got["category"] != "bonus" ||
		got["note"] != "" || got["date"] != "2026-12-02" || got["id"] != orig["id"] ||
		got["created_at"] != orig["created_at"] {
		t.Fatalf("unexpected updated object: %v", got)
	}

	valid := `{"type":"income","amount":1,"category":"x","date":"2026-12-02"}`
	expectError(t, do(t, h, "PUT", "/transactions/999", valid), http.StatusNotFound)
	expectError(t, do(t, h, "PUT", "/transactions/abc", valid), http.StatusBadRequest)
	expectError(t, do(t, h, "PUT", "/transactions/"+id, `{"type":"income","amount":1.234,"category":"x","date":"2026-12-02"}`), http.StatusBadRequest)
	expectError(t, do(t, h, "PUT", "/transactions/"+id, `not json`), http.StatusBadRequest)
}

func TestDelete(t *testing.T) {
	h := newTestServer(t)
	id := create(t, h, `{"type":"expense","amount":10,"category":"food","date":"2026-12-01"}`)["id"].(json.Number).String()

	rec := do(t, h, "DELETE", "/transactions/"+id, "")
	expectStatus(t, rec, http.StatusNoContent)
	if rec.Body.Len() != 0 {
		t.Fatalf("204 should have no body, got %q", rec.Body.String())
	}
	expectError(t, do(t, h, "GET", "/transactions/"+id, ""), http.StatusNotFound)
	expectError(t, do(t, h, "DELETE", "/transactions/"+id, ""), http.StatusNotFound)
	expectError(t, do(t, h, "DELETE", "/transactions/abc", ""), http.StatusBadRequest)
}

func TestSummary(t *testing.T) {
	h := newTestServer(t)
	// November: should not be counted in the December summary.
	create(t, h, `{"type":"income","amount":5000,"category":"salary","date":"2026-11-25"}`)
	create(t, h, `{"type":"expense","amount":700,"category":"food","date":"2026-11-30"}`)
	// December
	create(t, h, `{"type":"income","amount":1000.50,"category":"salary","date":"2026-12-01"}`)
	create(t, h, `{"type":"expense","amount":150.25,"category":"food","date":"2026-12-02"}`)
	create(t, h, `{"type":"expense","amount":49.75,"category":"food","date":"2026-12-31"}`)
	create(t, h, `{"type":"expense","amount":2000,"category":"rent","date":"2026-12-03"}`)

	rec := do(t, h, "GET", "/summary?month=2026-12", "")
	expectStatus(t, rec, http.StatusOK)
	var got struct {
		Month        string      `json:"month"`
		TotalIncome  json.Number `json:"total_income"`
		TotalExpense json.Number `json:"total_expense"`
		Balance      json.Number `json:"balance"`
		ByCategory   []struct {
			Type     string      `json:"type"`
			Category string      `json:"category"`
			Total    json.Number `json:"total"`
		} `json:"by_category"`
	}
	decode(t, rec, &got)

	if got.Month != "2026-12" || got.TotalIncome != "1000.50" || got.TotalExpense != "2200.00" || got.Balance != "-1199.50" {
		t.Fatalf("unexpected totals: %+v", got)
	}
	var cats []string
	for _, c := range got.ByCategory {
		cats = append(cats, c.Type+"/"+c.Category+"="+c.Total.String())
	}
	want := "expense/food=200.00,expense/rent=2000.00,income/salary=1000.50"
	if strings.Join(cats, ",") != want {
		t.Fatalf("by_category = %v, want %s", cats, want)
	}
}

func TestSummaryEmptyMonth(t *testing.T) {
	h := newTestServer(t)
	rec := do(t, h, "GET", "/summary?month=2026-01", "")
	expectStatus(t, rec, http.StatusOK)
	want := `{"month":"2026-01","total_income":0.00,"total_expense":0.00,"balance":0.00,"by_category":[]}`
	if body := strings.TrimSpace(rec.Body.String()); body != want {
		t.Fatalf("body = %s, want %s", body, want)
	}
}

func TestSummaryBadMonth(t *testing.T) {
	h := newTestServer(t)
	expectError(t, do(t, h, "GET", "/summary", ""), http.StatusBadRequest)
	expectError(t, do(t, h, "GET", "/summary?month=2026-1", ""), http.StatusBadRequest)
	expectError(t, do(t, h, "GET", "/summary?month=2026-12-01", ""), http.StatusBadRequest)
}

func TestSatangMarshalNegative(t *testing.T) {
	cases := map[Satang]string{-5025: "-50.25", -25: "-0.25", 0: "0.00", 7: "0.07", 15025: "150.25"}
	for in, want := range cases {
		b, _ := json.Marshal(in)
		if string(b) != want {
			t.Errorf("%d -> %s, want %s", in, b, want)
		}
	}
}

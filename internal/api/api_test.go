package api_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/timgrob/grobr-app-backend/internal/api"
	"github.com/timgrob/grobr-app-backend/internal/db"
	"github.com/timgrob/grobr-app-backend/internal/quiz"
)

func newTestServer(t *testing.T) http.Handler {
	t.Helper()
	ctx := context.Background()
	d, err := db.Open(ctx, db.SQLite, t.TempDir()+"/api.db")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { d.Close() })
	if err := d.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	s := quiz.NewStore(d.DB)

	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	q2025 := &quiz.Quiz{Year: 2025, Title: "Christmas 2025", Published: true}
	q2026 := &quiz.Quiz{Year: 2026, Title: "Christmas 2026", Description: "Merry Christmas!", Published: true}
	q2027 := &quiz.Quiz{Year: 2027, Title: "Secret draft"}
	for _, q := range []*quiz.Quiz{q2025, q2026, q2027} {
		must(s.CreateQuiz(ctx, q))
	}
	math := &quiz.Category{Slug: "math", Name: "High-school math"}
	med := &quiz.Category{Slug: "medicine", Name: "Medicine"}
	for _, c := range []*quiz.Category{math, med} {
		must(s.UpsertCategory(ctx, c))
	}
	for _, q := range []*quiz.Question{
		{QuizID: q2026.ID, CategoryID: math.ID, Position: 1, Kind: quiz.MultipleChoice, Prompt: "Derivative of x^2?", Points: 2,
			Explanation: "Power rule", Options: []quiz.Option{{Position: 1, Text: "2x", IsCorrect: true}, {Position: 2, Text: "x"}}},
		{QuizID: q2026.ID, CategoryID: math.ID, Position: 2, Kind: quiz.FreeText, Prompt: "What is 7 x 8?", Points: 1,
			Options: []quiz.Option{{Text: "56", IsCorrect: true}}},
		{QuizID: q2026.ID, CategoryID: med.ID, Position: 1, Kind: quiz.MultipleChoice, Prompt: "Largest organ?", Points: 1,
			Options: []quiz.Option{{Position: 1, Text: "Skin", IsCorrect: true}, {Position: 2, Text: "Liver"}}},
		{QuizID: q2027.ID, CategoryID: med.ID, Kind: quiz.FreeText, Prompt: "Next year's secret", Points: 1},
	} {
		must(s.CreateQuestion(ctx, q))
	}

	mux := http.NewServeMux()
	api.New(s, nil).Routes(mux)
	return api.CORS([]string{"*"}, mux)
}

func get(t *testing.T, h http.Handler, path string, wantStatus int, out any) string {
	t.Helper()
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
	if rec.Code != wantStatus {
		t.Fatalf("GET %s: status %d, want %d; body %s", path, rec.Code, wantStatus, rec.Body)
	}
	if ct := rec.Header().Get("Content-Type"); ct != "application/json" {
		t.Fatalf("GET %s: Content-Type %q", path, ct)
	}
	if out != nil {
		if err := json.Unmarshal(rec.Body.Bytes(), out); err != nil {
			t.Fatalf("GET %s: decode: %v", path, err)
		}
	}
	return rec.Body.String()
}

func TestQuiz(t *testing.T) {
	h := newTestServer(t)

	var cur api.QuizResponse
	get(t, h, "/api/v1/quizzes/current", http.StatusOK, &cur)
	if cur.Year != 2026 || cur.Title != "Christmas 2026" || cur.Description != "Merry Christmas!" {
		t.Fatalf("current quiz = %+v", cur)
	}
	var old api.QuizResponse
	get(t, h, "/api/v1/quizzes/2025", http.StatusOK, &old)
	if old.Year != 2025 {
		t.Fatalf("2025 quiz = %+v", old)
	}
	get(t, h, "/api/v1/quizzes/2027", http.StatusNotFound, nil) // unpublished
	get(t, h, "/api/v1/quizzes/1999", http.StatusNotFound, nil)
	get(t, h, "/api/v1/quizzes/abc", http.StatusBadRequest, nil)
	get(t, h, "/api/v1/quizzes/2027/questions", http.StatusNotFound, nil)
}

func TestCategories(t *testing.T) {
	h := newTestServer(t)
	var cats []api.CategoryResponse
	get(t, h, "/api/v1/quizzes/current/categories", http.StatusOK, &cats)
	if len(cats) != 2 || cats[0].Slug != "math" || cats[0].QuestionCount != 2 || cats[1].Slug != "medicine" || cats[1].QuestionCount != 1 {
		t.Fatalf("categories = %+v", cats)
	}
	var none []api.CategoryResponse
	if body := get(t, h, "/api/v1/quizzes/2025/categories", http.StatusOK, &none); strings.TrimSpace(body) != "[]" {
		t.Fatalf("empty quiz categories body = %s, want []", body)
	}
}

func TestQuestions(t *testing.T) {
	h := newTestServer(t)
	var qs []api.QuestionResponse
	body := get(t, h, "/api/v1/quizzes/2026/questions", http.StatusOK, &qs)
	if len(qs) != 3 {
		t.Fatalf("got %d questions, want 3", len(qs))
	}
	if qs[0].Prompt != "Derivative of x^2?" || qs[0].Category != "math" || qs[0].Points != 2 || len(qs[0].Options) != 2 {
		t.Fatalf("first question = %+v", qs[0])
	}
	if qs[1].Kind != quiz.FreeText || qs[1].Options != nil {
		t.Fatalf("free-text question must not expose its accepted answers: %+v", qs[1])
	}
	for _, leak := range []string{"isCorrect", "IsCorrect", "is_correct", "explanation", "Power rule", `"56"`} {
		if strings.Contains(body, leak) {
			t.Fatalf("response leaks %q: %s", leak, body)
		}
	}

	var med []api.QuestionResponse
	get(t, h, "/api/v1/quizzes/current/questions?category=medicine", http.StatusOK, &med)
	if len(med) != 1 || med[0].Prompt != "Largest organ?" {
		t.Fatalf("medicine questions = %+v", med)
	}
	get(t, h, "/api/v1/quizzes/current/questions?category=astrology", http.StatusNotFound, nil)
}

func TestCORS(t *testing.T) {
	h := newTestServer(t)

	req := httptest.NewRequest(http.MethodOptions, "/api/v1/quizzes/current", nil)
	req.Header.Set("Origin", "https://quiz.example")
	req.Header.Set("Access-Control-Request-Method", "GET")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusNoContent || rec.Header().Get("Access-Control-Allow-Origin") != "*" {
		t.Fatalf("preflight: %d %v", rec.Code, rec.Header())
	}

	only := api.CORS([]string{"https://quiz.example"}, http.NotFoundHandler())
	for origin, want := range map[string]string{"https://quiz.example": "https://quiz.example", "https://evil.example": ""} {
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		req.Header.Set("Origin", origin)
		rec := httptest.NewRecorder()
		only.ServeHTTP(rec, req)
		if got := rec.Header().Get("Access-Control-Allow-Origin"); got != want {
			t.Fatalf("origin %s: Allow-Origin %q, want %q", origin, got, want)
		}
	}
}

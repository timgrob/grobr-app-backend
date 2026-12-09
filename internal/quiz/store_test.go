package quiz_test

import (
	"context"
	"errors"
	"os"
	"testing"

	"github.com/timgrob/grobr-app-backend/internal/db"
	"github.com/timgrob/grobr-app-backend/internal/quiz"
)

// openStores returns a fresh, migrated store for SQLite and, when
// TEST_POSTGRES_URL is set, for PostgreSQL too.
func openStores(t *testing.T) map[string]*quiz.Store {
	t.Helper()
	ctx := context.Background()
	stores := map[string]*quiz.Store{}

	sqlite, err := db.Open(ctx, db.SQLite, t.TempDir()+"/test.db")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { sqlite.Close() })
	if err := sqlite.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	stores["sqlite"] = quiz.NewStore(sqlite.DB)

	if url := os.Getenv("TEST_POSTGRES_URL"); url != "" {
		pg, err := db.Open(ctx, db.Postgres, url)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { pg.Close() })
		if _, err := pg.ExecContext(ctx, `DROP SCHEMA public CASCADE; CREATE SCHEMA public;`); err != nil {
			t.Fatal(err)
		}
		if err := pg.Migrate(ctx); err != nil {
			t.Fatal(err)
		}
		stores["postgres"] = quiz.NewStore(pg.DB)
	}
	return stores
}

func TestStore(t *testing.T) {
	for name, s := range openStores(t) {
		t.Run(name, func(t *testing.T) { testStore(t, s) })
	}
}

func testStore(t *testing.T, s *quiz.Store) {
	ctx := context.Background()

	if _, err := s.CurrentQuiz(ctx); !errors.Is(err, quiz.ErrNotFound) {
		t.Fatalf("CurrentQuiz on empty db: got %v, want ErrNotFound", err)
	}

	q2025 := &quiz.Quiz{Year: 2025, Title: "Christmas 2025", Published: true}
	q2026 := &quiz.Quiz{Year: 2026, Title: "Christmas 2026", Published: true}
	q2027 := &quiz.Quiz{Year: 2027, Title: "Christmas 2027 draft"}
	for _, q := range []*quiz.Quiz{q2025, q2026, q2027} {
		if err := s.CreateQuiz(ctx, q); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.CreateQuiz(ctx, &quiz.Quiz{Year: 2026, Title: "dup"}); err == nil {
		t.Fatal("expected unique-year error")
	}

	cur, err := s.CurrentQuiz(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if cur.ID != q2026.ID || !cur.Published {
		t.Fatalf("CurrentQuiz = %+v, want the published 2026 quiz", cur)
	}
	if got, err := s.GetQuizByYear(ctx, 2027); err != nil || got.ID != q2027.ID || got.Published {
		t.Fatalf("GetQuizByYear(2027) = %+v, %v", got, err)
	}
	if _, err := s.GetQuiz(ctx, 9999); !errors.Is(err, quiz.ErrNotFound) {
		t.Fatalf("GetQuiz missing: got %v", err)
	}

	math := &quiz.Category{Slug: "math", Name: "High-school math"}
	med := &quiz.Category{Slug: "medicine", Name: "Medicine"}
	lit := &quiz.Category{Slug: "literature", Name: "Literature"}
	for _, c := range []*quiz.Category{math, med, lit} {
		if err := s.UpsertCategory(ctx, c); err != nil {
			t.Fatal(err)
		}
	}
	// Upserting the same slug keeps the ID and updates the name.
	again := &quiz.Category{Slug: "math", Name: "Mathematics"}
	if err := s.UpsertCategory(ctx, again); err != nil {
		t.Fatal(err)
	}
	if again.ID != math.ID {
		t.Fatalf("upsert changed ID: %d -> %d", math.ID, again.ID)
	}

	questions := []*quiz.Question{
		{QuizID: q2026.ID, CategoryID: math.ID, Position: 2, Kind: quiz.FreeText, Prompt: "What is 7 x 8?", Points: 1,
			Options: []quiz.Option{{Text: "56", IsCorrect: true}}},
		{QuizID: q2026.ID, CategoryID: math.ID, Position: 1, Kind: quiz.MultipleChoice, Prompt: "Derivative of x^2?", Points: 2,
			Options: []quiz.Option{
				{Position: 1, Text: "2x", IsCorrect: true},
				{Position: 2, Text: "x"},
				{Position: 3, Text: "x^3/3"},
			}},
		{QuizID: q2026.ID, CategoryID: med.ID, Position: 1, Kind: quiz.MultipleChoice, Prompt: "Largest organ?", Points: 1,
			Options: []quiz.Option{{Position: 1, Text: "Skin", IsCorrect: true}, {Position: 2, Text: "Liver"}}},
		{QuizID: q2025.ID, CategoryID: lit.ID, Kind: quiz.FreeText, Prompt: "Author of Faust?",
			Options: []quiz.Option{{Text: "Goethe", IsCorrect: true}}},
	}
	for _, q := range questions {
		if err := s.CreateQuestion(ctx, q); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.CreateQuestion(ctx, &quiz.Question{QuizID: q2026.ID, CategoryID: math.ID, Kind: "essay", Prompt: "x"}); err == nil {
		t.Fatal("expected invalid-kind error")
	}
	if err := s.CreateQuestion(ctx, &quiz.Question{QuizID: q2026.ID, CategoryID: 9999, Kind: quiz.FreeText, Prompt: "x"}); err == nil {
		t.Fatal("expected foreign-key error for unknown category")
	}

	cats, err := s.ListCategories(ctx, q2026.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(cats) != 2 || cats[0].Slug != "math" || cats[0].Name != "Mathematics" || cats[1].Slug != "medicine" {
		t.Fatalf("ListCategories(2026) = %+v, want math then medicine", cats)
	}

	all, err := s.ListQuestions(ctx, q2026.ID, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(all) != 3 {
		t.Fatalf("ListQuestions(2026) returned %d questions, want 3", len(all))
	}
	if all[0].Prompt != "Derivative of x^2?" || len(all[0].Options) != 3 || !all[0].Options[0].IsCorrect || all[0].Options[1].IsCorrect {
		t.Fatalf("first question = %+v", all[0])
	}
	if all[1].Kind != quiz.FreeText || all[1].Options[0].Text != "56" {
		t.Fatalf("second question = %+v", all[1])
	}

	medOnly, err := s.ListQuestions(ctx, q2026.ID, med.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(medOnly) != 1 || medOnly[0].Prompt != "Largest organ?" {
		t.Fatalf("ListQuestions(2026, medicine) = %+v", medOnly)
	}
}

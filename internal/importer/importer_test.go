package importer_test

import (
	"context"
	"os"
	"strings"
	"testing"

	"github.com/timgrob/grobr-app-backend/internal/db"
	"github.com/timgrob/grobr-app-backend/internal/importer"
	"github.com/timgrob/grobr-app-backend/internal/quiz"
)

func openStores(t *testing.T) map[string]*quiz.Store {
	t.Helper()
	ctx := context.Background()
	stores := map[string]*quiz.Store{}
	sqlite, err := db.Open(ctx, db.SQLite, t.TempDir()+"/import.db")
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

func TestExampleFileIsValid(t *testing.T) {
	f, err := importer.ParseFile("../../questions/example.yaml")
	if err != nil {
		t.Fatal(err)
	}
	if err := f.Validate(); err != nil {
		t.Fatalf("example.yaml is invalid:\n%v", err)
	}
}

func TestImport(t *testing.T) {
	for name, s := range openStores(t) {
		t.Run(name, func(t *testing.T) { testImport(t, s) })
	}
}

func testImport(t *testing.T, s *quiz.Store) {
	ctx := context.Background()
	f, err := importer.ParseFile("../../questions/example.yaml")
	if err != nil {
		t.Fatal(err)
	}
	f.Published = true

	sum, err := importer.Import(ctx, s, f)
	if err != nil {
		t.Fatal(err)
	}
	if sum.Categories != 4 || sum.Questions != 8 || sum.ReplacedQuestions != 0 {
		t.Fatalf("first import summary = %+v", sum)
	}

	qz, err := s.CurrentQuiz(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if qz.Year != 2026 || qz.Title != "Grob Family Christmas Quiz 2026" {
		t.Fatalf("quiz = %+v", qz)
	}
	qs, err := s.ListQuestions(ctx, qz.ID, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(qs) != 8 {
		t.Fatalf("got %d questions, want 8", len(qs))
	}
	var deriv, angles *quiz.Question
	for i := range qs {
		switch {
		case strings.HasPrefix(qs[i].Prompt, "What is the derivative"):
			deriv = &qs[i]
		case strings.HasPrefix(qs[i].Prompt, "What is the sum of the interior"):
			angles = &qs[i]
		}
	}
	if deriv == nil || deriv.Kind != quiz.MultipleChoice || deriv.Points != 2 || len(deriv.Options) != 4 ||
		!deriv.Options[0].IsCorrect || deriv.Options[1].IsCorrect || deriv.Position != 1 {
		t.Fatalf("derivative question = %+v", deriv)
	}
	if angles == nil || angles.Kind != quiz.FreeText || angles.Points != 1 || len(angles.Options) != 3 || !angles.Options[2].IsCorrect {
		t.Fatalf("angles question = %+v", angles)
	}

	// Re-import an edited file: questions are replaced, not duplicated.
	f.Title = "Renamed"
	f.Categories = f.Categories[:1]
	f.Categories[0].Questions = f.Categories[0].Questions[:1]
	sum, err = importer.Import(ctx, s, f)
	if err != nil {
		t.Fatal(err)
	}
	if sum.Questions != 1 || sum.ReplacedQuestions != 8 {
		t.Fatalf("re-import summary = %+v", sum)
	}
	qz2, _ := s.GetQuizByYear(ctx, 2026)
	if qz2.ID != qz.ID || qz2.Title != "Renamed" {
		t.Fatalf("re-import should update the same quiz: %+v", qz2)
	}
	if qs, _ := s.ListQuestions(ctx, qz.ID, 0); len(qs) != 1 {
		t.Fatalf("after re-import got %d questions, want 1", len(qs))
	}

	// A failing import leaves the database untouched.
	f.Categories = append(f.Categories, importer.CategoryFile{Slug: "bad", Name: "Bad"}) // no questions
	if _, err := importer.Import(ctx, s, f); err == nil {
		t.Fatal("expected validation error")
	}
	if qs, _ := s.ListQuestions(ctx, qz.ID, 0); len(qs) != 1 {
		t.Fatalf("failed import changed questions: %d", len(qs))
	}
}

func TestValidate(t *testing.T) {
	const bad = `
year: 26
title: ""
categories:
  - slug: High School
    name: ""
    questions:
      - prompt: ""
        points: -1
        options:
          - text: only one
      - prompt: both
        options: [{text: a, correct: true}, {text: b}]
        answers: [a]
      - prompt: neither
  - slug: empty
    name: Empty
`
	f, err := importer.Parse(strings.NewReader(bad))
	if err != nil {
		t.Fatal(err)
	}
	err = f.Validate()
	if err == nil {
		t.Fatal("expected errors")
	}
	for _, want := range []string{
		"year: must be a four-digit year",
		"title: is required",
		"slug must be lowercase",
		"name is required",
		"question 1: prompt is required",
		"points must not be negative",
		"needs at least 2 options",
		"no option is marked correct",
		"not both",
		"question 3: needs options",
		`category "empty": has no questions`,
	} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("missing error %q in:\n%v", want, err)
		}
	}
}

func TestParseRejectsUnknownKeys(t *testing.T) {
	_, err := importer.Parse(strings.NewReader("year: 2026\ntitel: typo\n"))
	if err == nil || !strings.Contains(err.Error(), "titel") {
		t.Fatalf("expected unknown-field error, got %v", err)
	}
	if _, err := importer.Parse(strings.NewReader("")); err == nil {
		t.Fatal("expected error for empty file")
	}
}

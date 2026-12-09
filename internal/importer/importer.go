// Package importer loads a year's quiz from a YAML file into the database.
//
// Importing is a replace: the quiz for the file's year is created or updated,
// all of its existing questions are deleted, and the questions from the file
// are inserted, all in one transaction. Re-running an import with an edited
// file is therefore safe. Categories are shared across years and are upserted
// by slug.
package importer

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"regexp"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/timgrob/grobr-app-backend/internal/quiz"
)

// File is the YAML layout of a quiz file. See questions/example.yaml.
type File struct {
	Year        int            `yaml:"year"`
	Title       string         `yaml:"title"`
	Description string         `yaml:"description"`
	Published   bool           `yaml:"published"`
	Categories  []CategoryFile `yaml:"categories"`
}

// CategoryFile is one category with its questions.
type CategoryFile struct {
	Slug        string         `yaml:"slug"`
	Name        string         `yaml:"name"`
	Description string         `yaml:"description"`
	Questions   []QuestionFile `yaml:"questions"`
}

// QuestionFile is one question. Give either options (multiple choice) or
// answers (free text, matched by the answer check later), not both.
type QuestionFile struct {
	Prompt      string       `yaml:"prompt"`
	Points      *int         `yaml:"points"` // default 1
	Explanation string       `yaml:"explanation"`
	Options     []OptionFile `yaml:"options"`
	Answers     []string     `yaml:"answers"`
}

// OptionFile is a multiple-choice option.
type OptionFile struct {
	Text    string `yaml:"text"`
	Correct bool   `yaml:"correct"`
}

// Parse decodes a quiz file. Unknown keys are rejected so that typos such as
// "corect: true" are caught instead of silently ignored.
func Parse(r io.Reader) (*File, error) {
	dec := yaml.NewDecoder(r)
	dec.KnownFields(true)
	var f File
	if err := dec.Decode(&f); err != nil {
		if errors.Is(err, io.EOF) {
			return nil, errors.New("file is empty")
		}
		return nil, fmt.Errorf("parse: %w", err)
	}
	return &f, nil
}

// ParseFile reads and decodes the quiz file at path.
func ParseFile(path string) (*File, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return Parse(bytes.NewReader(data))
}

var slugRE = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)

// Validate checks the file and returns all problems found, joined into one
// error, or nil.
func (f *File) Validate() error {
	var errs []error
	add := func(format string, args ...any) { errs = append(errs, fmt.Errorf(format, args...)) }

	if f.Year < 1900 || f.Year > 9999 {
		add("year: must be a four-digit year, got %d", f.Year)
	}
	if strings.TrimSpace(f.Title) == "" {
		add("title: is required")
	}
	if len(f.Categories) == 0 {
		add("categories: at least one category is required")
	}
	seen := map[string]bool{}
	for i, c := range f.Categories {
		where := fmt.Sprintf("categories[%d]", i)
		if c.Slug != "" {
			where = fmt.Sprintf("category %q", c.Slug)
		}
		switch {
		case !slugRE.MatchString(c.Slug):
			add("%s: slug must be lowercase letters, digits and dashes, e.g. high-school-math", where)
		case seen[c.Slug]:
			add("%s: slug is used twice", where)
		}
		seen[c.Slug] = true
		if strings.TrimSpace(c.Name) == "" {
			add("%s: name is required", where)
		}
		if len(c.Questions) == 0 {
			add("%s: has no questions", where)
		}
		for j, q := range c.Questions {
			qw := fmt.Sprintf("%s, question %d", where, j+1)
			if strings.TrimSpace(q.Prompt) == "" {
				add("%s: prompt is required", qw)
			}
			if q.Points != nil && *q.Points < 0 {
				add("%s: points must not be negative", qw)
			}
			switch {
			case len(q.Options) > 0 && len(q.Answers) > 0:
				add("%s: give either options (multiple choice) or answers (free text), not both", qw)
			case len(q.Options) > 0:
				correct := 0
				for k, o := range q.Options {
					if strings.TrimSpace(o.Text) == "" {
						add("%s: option %d has no text", qw, k+1)
					}
					if o.Correct {
						correct++
					}
				}
				if len(q.Options) < 2 {
					add("%s: needs at least 2 options", qw)
				}
				if correct == 0 {
					add("%s: no option is marked correct: true", qw)
				}
			case len(q.Answers) > 0:
				for k, a := range q.Answers {
					if strings.TrimSpace(a) == "" {
						add("%s: answer %d is empty", qw, k+1)
					}
				}
			default:
				add("%s: needs options (multiple choice) or answers (free text)", qw)
			}
		}
	}
	return errors.Join(errs...)
}

// Summary describes what an import did.
type Summary struct {
	Year              int
	Categories        int
	Questions         int
	ReplacedQuestions int64
}

// Import validates f and writes it to the database in one transaction.
func Import(ctx context.Context, store *quiz.Store, f *File) (Summary, error) {
	sum := Summary{Year: f.Year}
	if err := f.Validate(); err != nil {
		return sum, err
	}
	err := store.WithTx(ctx, func(tx *quiz.Store) error {
		qz := &quiz.Quiz{Year: f.Year, Title: f.Title, Description: f.Description, Published: f.Published}
		if err := tx.UpsertQuiz(ctx, qz); err != nil {
			return err
		}
		n, err := tx.DeleteQuestions(ctx, qz.ID)
		if err != nil {
			return err
		}
		sum.ReplacedQuestions = n
		for _, c := range f.Categories {
			cat := &quiz.Category{Slug: c.Slug, Name: c.Name, Description: c.Description}
			if err := tx.UpsertCategory(ctx, cat); err != nil {
				return err
			}
			sum.Categories++
			for i, qf := range c.Questions {
				q := toQuestion(qf, qz.ID, cat.ID, i+1)
				if err := tx.CreateQuestion(ctx, q); err != nil {
					return fmt.Errorf("category %q, question %d: %w", c.Slug, i+1, err)
				}
				sum.Questions++
			}
		}
		return nil
	})
	return sum, err
}

func toQuestion(qf QuestionFile, quizID, categoryID int64, position int) *quiz.Question {
	points := 1
	if qf.Points != nil {
		points = *qf.Points
	}
	q := &quiz.Question{
		QuizID: quizID, CategoryID: categoryID, Position: position,
		Prompt: strings.TrimSpace(qf.Prompt), Points: points, Explanation: strings.TrimSpace(qf.Explanation),
	}
	if len(qf.Options) > 0 {
		q.Kind = quiz.MultipleChoice
		for i, o := range qf.Options {
			q.Options = append(q.Options, quiz.Option{Position: i + 1, Text: strings.TrimSpace(o.Text), IsCorrect: o.Correct})
		}
	} else {
		q.Kind = quiz.FreeText
		for i, a := range qf.Answers {
			q.Options = append(q.Options, quiz.Option{Position: i + 1, Text: strings.TrimSpace(a), IsCorrect: true})
		}
	}
	return q
}

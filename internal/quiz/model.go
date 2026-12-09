// Package quiz holds the domain model and the database store for quizzes,
// categories and questions.
package quiz

import (
	"errors"
	"time"
)

// ErrNotFound is returned when a requested record does not exist.
var ErrNotFound = errors.New("not found")

// Kind is the type of a question.
type Kind string

const (
	// MultipleChoice questions show their options to the player; one or more
	// options are marked correct.
	MultipleChoice Kind = "multiple_choice"
	// FreeText questions show no options; the options stored for them are the
	// accepted answers.
	FreeText Kind = "free_text"
)

// Valid reports whether k is a known question kind.
func (k Kind) Valid() bool { return k == MultipleChoice || k == FreeText }

// Quiz is one edition of the quiz, typically one per Christmas.
type Quiz struct {
	ID          int64
	Year        int
	Title       string
	Description string
	Published   bool
	CreatedAt   time.Time
}

// Category groups questions, e.g. "High-school math" or "Medicine".
// Categories are shared across years.
type Category struct {
	ID          int64
	Slug        string
	Name        string
	Description string
}

// Question belongs to one quiz and one category.
type Question struct {
	ID          int64
	QuizID      int64
	CategoryID  int64
	Position    int
	Kind        Kind
	Prompt      string
	Points      int
	Explanation string
	Options     []Option
}

// Option is an answer option (multiple choice) or an accepted answer (free text).
type Option struct {
	ID        int64
	Position  int
	Text      string
	IsCorrect bool
}

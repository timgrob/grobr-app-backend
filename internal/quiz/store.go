package quiz

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
)

// Store reads and writes quiz data. Queries use $N placeholders, which both
// PostgreSQL and SQLite understand, so the same SQL runs on either.
type Store struct {
	conn *sql.DB
	tx   *sql.Tx // set inside WithTx
	db   querier // conn or tx
}

type querier interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

// NewStore returns a Store backed by db.
func NewStore(db *sql.DB) *Store { return &Store{conn: db, db: db} }

// WithTx runs fn with a Store whose operations all happen in one
// transaction. The transaction is committed if fn returns nil and rolled back
// otherwise.
func (s *Store) WithTx(ctx context.Context, fn func(*Store) error) error {
	if s.tx != nil {
		return fn(s)
	}
	tx, err := s.conn.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin transaction: %w", err)
	}
	defer tx.Rollback() //nolint:errcheck // no-op after commit
	if err := fn(&Store{conn: s.conn, tx: tx, db: tx}); err != nil {
		return err
	}
	return tx.Commit()
}

// UpsertQuiz inserts the quiz for q.Year or updates the title, description
// and published flag of the existing one, and sets q.ID and q.CreatedAt.
func (s *Store) UpsertQuiz(ctx context.Context, q *Quiz) error {
	err := s.db.QueryRowContext(ctx,
		`INSERT INTO quizzes (year, title, description, published) VALUES ($1, $2, $3, $4)
		 ON CONFLICT (year) DO UPDATE SET title = excluded.title,
		   description = excluded.description, published = excluded.published
		 RETURNING id, created_at`,
		q.Year, q.Title, q.Description, q.Published,
	).Scan(&q.ID, &q.CreatedAt)
	if err != nil {
		return fmt.Errorf("upsert quiz %d: %w", q.Year, err)
	}
	return nil
}

// DeleteQuestions removes all questions (and their options) of a quiz and
// returns how many were deleted.
func (s *Store) DeleteQuestions(ctx context.Context, quizID int64) (int64, error) {
	// Options are deleted explicitly rather than relying on ON DELETE CASCADE,
	// which SQLite only honours when foreign keys are enabled.
	if _, err := s.db.ExecContext(ctx,
		`DELETE FROM question_options WHERE question_id IN (SELECT id FROM questions WHERE quiz_id = $1)`, quizID); err != nil {
		return 0, fmt.Errorf("delete question options: %w", err)
	}
	res, err := s.db.ExecContext(ctx, `DELETE FROM questions WHERE quiz_id = $1`, quizID)
	if err != nil {
		return 0, fmt.Errorf("delete questions: %w", err)
	}
	return res.RowsAffected()
}

// CreateQuiz inserts a quiz and sets its ID.
func (s *Store) CreateQuiz(ctx context.Context, q *Quiz) error {
	err := s.db.QueryRowContext(ctx,
		`INSERT INTO quizzes (year, title, description, published)
		 VALUES ($1, $2, $3, $4) RETURNING id, created_at`,
		q.Year, q.Title, q.Description, q.Published,
	).Scan(&q.ID, &q.CreatedAt)
	if err != nil {
		return fmt.Errorf("create quiz %d: %w", q.Year, err)
	}
	return nil
}

const quizColumns = `id, year, title, description, published, created_at`

func scanQuiz(row interface{ Scan(...any) error }) (*Quiz, error) {
	var q Quiz
	if err := row.Scan(&q.ID, &q.Year, &q.Title, &q.Description, &q.Published, &q.CreatedAt); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return &q, nil
}

// GetQuiz returns the quiz with the given ID.
func (s *Store) GetQuiz(ctx context.Context, id int64) (*Quiz, error) {
	return scanQuiz(s.db.QueryRowContext(ctx,
		`SELECT `+quizColumns+` FROM quizzes WHERE id = $1`, id))
}

// GetQuizByYear returns the quiz for the given year.
func (s *Store) GetQuizByYear(ctx context.Context, year int) (*Quiz, error) {
	return scanQuiz(s.db.QueryRowContext(ctx,
		`SELECT `+quizColumns+` FROM quizzes WHERE year = $1`, year))
}

// CurrentQuiz returns the most recent published quiz.
func (s *Store) CurrentQuiz(ctx context.Context) (*Quiz, error) {
	return scanQuiz(s.db.QueryRowContext(ctx,
		`SELECT `+quizColumns+` FROM quizzes WHERE published ORDER BY year DESC LIMIT 1`))
}

// UpsertCategory inserts a category or updates the name and description of an
// existing one with the same slug, and sets its ID.
func (s *Store) UpsertCategory(ctx context.Context, c *Category) error {
	err := s.db.QueryRowContext(ctx,
		`INSERT INTO categories (slug, name, description) VALUES ($1, $2, $3)
		 ON CONFLICT (slug) DO UPDATE SET name = excluded.name, description = excluded.description
		 RETURNING id`,
		c.Slug, c.Name, c.Description,
	).Scan(&c.ID)
	if err != nil {
		return fmt.Errorf("upsert category %q: %w", c.Slug, err)
	}
	return nil
}

// ListCategories returns the categories that have at least one question in
// the given quiz, ordered by name.
func (s *Store) ListCategories(ctx context.Context, quizID int64) ([]Category, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT c.id, c.slug, c.name, c.description FROM categories c
		 WHERE EXISTS (SELECT 1 FROM questions q WHERE q.category_id = c.id AND q.quiz_id = $1)
		 ORDER BY c.name`, quizID)
	if err != nil {
		return nil, fmt.Errorf("list categories: %w", err)
	}
	defer rows.Close()
	var out []Category
	for rows.Next() {
		var c Category
		if err := rows.Scan(&c.ID, &c.Slug, &c.Name, &c.Description); err != nil {
			return nil, fmt.Errorf("list categories: %w", err)
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// CreateQuestion inserts a question with its options in one transaction and
// sets the IDs.
func (s *Store) CreateQuestion(ctx context.Context, q *Question) error {
	if !q.Kind.Valid() {
		return fmt.Errorf("create question: invalid kind %q", q.Kind)
	}
	return s.WithTx(ctx, func(tx *Store) error {
		err := tx.db.QueryRowContext(ctx,
			`INSERT INTO questions (quiz_id, category_id, position, kind, prompt, points, explanation)
			 VALUES ($1, $2, $3, $4, $5, $6, $7) RETURNING id`,
			q.QuizID, q.CategoryID, q.Position, string(q.Kind), q.Prompt, q.Points, q.Explanation,
		).Scan(&q.ID)
		if err != nil {
			return fmt.Errorf("create question: %w", err)
		}
		for i := range q.Options {
			o := &q.Options[i]
			err = tx.db.QueryRowContext(ctx,
				`INSERT INTO question_options (question_id, position, text, is_correct)
				 VALUES ($1, $2, $3, $4) RETURNING id`,
				q.ID, o.Position, o.Text, o.IsCorrect,
			).Scan(&o.ID)
			if err != nil {
				return fmt.Errorf("create question option: %w", err)
			}
		}
		return nil
	})
}

// ListQuestions returns the questions of a quiz with their options, ordered by
// category and position. If categoryID is non-zero only that category is
// returned.
func (s *Store) ListQuestions(ctx context.Context, quizID, categoryID int64) ([]Question, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT q.id, q.quiz_id, q.category_id, q.position, q.kind, q.prompt, q.points, q.explanation,
		        o.id, o.position, o.text, o.is_correct
		 FROM questions q
		 LEFT JOIN question_options o ON o.question_id = q.id
		 WHERE q.quiz_id = $1 AND ($2 = 0 OR q.category_id = $2)
		 ORDER BY q.category_id, q.position, q.id, o.position, o.id`,
		quizID, categoryID)
	if err != nil {
		return nil, fmt.Errorf("list questions: %w", err)
	}
	defer rows.Close()

	var out []Question
	for rows.Next() {
		var (
			q    Question
			kind string
			oID  sql.NullInt64
			oPos sql.NullInt64
			oTxt sql.NullString
			oOK  sql.NullBool
		)
		if err := rows.Scan(&q.ID, &q.QuizID, &q.CategoryID, &q.Position, &kind, &q.Prompt, &q.Points,
			&q.Explanation, &oID, &oPos, &oTxt, &oOK); err != nil {
			return nil, fmt.Errorf("list questions: %w", err)
		}
		q.Kind = Kind(kind)
		if n := len(out); n == 0 || out[n-1].ID != q.ID {
			out = append(out, q)
		}
		if oID.Valid {
			last := &out[len(out)-1]
			last.Options = append(last.Options, Option{
				ID: oID.Int64, Position: int(oPos.Int64), Text: oTxt.String, IsCorrect: oOK.Bool,
			})
		}
	}
	return out, rows.Err()
}

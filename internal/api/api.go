// Package api exposes the quiz data over a read-only JSON REST API.
//
// Correct answers and explanations are never included in responses, so
// players cannot look them up in the browser's developer tools.
package api

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strconv"

	"github.com/timgrob/grobr-app-backend/internal/quiz"
)

// Server serves the API.
type Server struct {
	store *quiz.Store
	log   *slog.Logger
}

// New returns a Server reading from store.
func New(store *quiz.Store, log *slog.Logger) *Server {
	if log == nil {
		log = slog.Default()
	}
	return &Server{store: store, log: log}
}

// Routes registers the API routes on mux. {year} is a quiz year such as 2026,
// or "current" for the newest published quiz.
func (s *Server) Routes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/quizzes/{year}", s.getQuiz)
	mux.HandleFunc("GET /api/v1/quizzes/{year}/categories", s.listCategories)
	mux.HandleFunc("GET /api/v1/quizzes/{year}/questions", s.listQuestions)
}

// QuizResponse is the public view of a quiz.
type QuizResponse struct {
	Year        int    `json:"year"`
	Title       string `json:"title"`
	Description string `json:"description"`
}

// CategoryResponse is the public view of a category.
type CategoryResponse struct {
	Slug          string `json:"slug"`
	Name          string `json:"name"`
	Description   string `json:"description"`
	QuestionCount int    `json:"questionCount"`
}

// QuestionResponse is the public view of a question. Options are only sent
// for multiple-choice questions and never say which one is correct.
type QuestionResponse struct {
	ID       int64            `json:"id"`
	Category string           `json:"category"`
	Kind     quiz.Kind        `json:"kind"`
	Prompt   string           `json:"prompt"`
	Points   int              `json:"points"`
	Options  []OptionResponse `json:"options,omitempty"`
}

// OptionResponse is the public view of a multiple-choice option.
type OptionResponse struct {
	ID   int64  `json:"id"`
	Text string `json:"text"`
}

// resolveQuiz finds the published quiz named by the {year} path value. It
// writes the error response itself and returns nil when there is none.
func (s *Server) resolveQuiz(w http.ResponseWriter, r *http.Request) *quiz.Quiz {
	ctx := r.Context()
	param := r.PathValue("year")
	var (
		q   *quiz.Quiz
		err error
	)
	if param == "current" {
		q, err = s.store.CurrentQuiz(ctx)
	} else {
		year, convErr := strconv.Atoi(param)
		if convErr != nil {
			writeError(w, http.StatusBadRequest, `quiz year must be a number or "current"`)
			return nil
		}
		q, err = s.store.GetQuizByYear(ctx, year)
		// Unpublished quizzes stay hidden until they are released.
		if err == nil && !q.Published {
			err = quiz.ErrNotFound
		}
	}
	if errors.Is(err, quiz.ErrNotFound) {
		writeError(w, http.StatusNotFound, "quiz not found")
		return nil
	}
	if err != nil {
		s.internalError(w, r, err)
		return nil
	}
	return q
}

func (s *Server) getQuiz(w http.ResponseWriter, r *http.Request) {
	q := s.resolveQuiz(w, r)
	if q == nil {
		return
	}
	writeJSON(w, http.StatusOK, QuizResponse{Year: q.Year, Title: q.Title, Description: q.Description})
}

func (s *Server) listCategories(w http.ResponseWriter, r *http.Request) {
	q := s.resolveQuiz(w, r)
	if q == nil {
		return
	}
	cats, err := s.store.ListCategories(r.Context(), q.ID)
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	questions, err := s.store.ListQuestions(r.Context(), q.ID, 0)
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	counts := map[int64]int{}
	for _, qu := range questions {
		counts[qu.CategoryID]++
	}
	out := make([]CategoryResponse, 0, len(cats))
	for _, c := range cats {
		out = append(out, CategoryResponse{Slug: c.Slug, Name: c.Name, Description: c.Description, QuestionCount: counts[c.ID]})
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) listQuestions(w http.ResponseWriter, r *http.Request) {
	q := s.resolveQuiz(w, r)
	if q == nil {
		return
	}
	cats, err := s.store.ListCategories(r.Context(), q.ID)
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	slugs := make(map[int64]string, len(cats))
	var categoryID int64
	want := r.URL.Query().Get("category")
	for _, c := range cats {
		slugs[c.ID] = c.Slug
		if c.Slug == want {
			categoryID = c.ID
		}
	}
	if want != "" && categoryID == 0 {
		writeError(w, http.StatusNotFound, "category not found in this quiz")
		return
	}

	questions, err := s.store.ListQuestions(r.Context(), q.ID, categoryID)
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	out := make([]QuestionResponse, 0, len(questions))
	for _, qu := range questions {
		resp := QuestionResponse{ID: qu.ID, Category: slugs[qu.CategoryID], Kind: qu.Kind, Prompt: qu.Prompt, Points: qu.Points}
		if qu.Kind == quiz.MultipleChoice {
			for _, o := range qu.Options {
				resp.Options = append(resp.Options, OptionResponse{ID: o.ID, Text: o.Text})
			}
		}
		out = append(out, resp)
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) internalError(w http.ResponseWriter, r *http.Request, err error) {
	s.log.Error("request failed", "method", r.Method, "path", r.URL.Path, "err", err)
	writeError(w, http.StatusInternalServerError, "internal server error")
}

type errorResponse struct {
	Error string `json:"error"`
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, errorResponse{Error: msg})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(v); err != nil {
		slog.Error("write response", "err", err)
	}
}

# grobr-app-backend
A backend, which serves riddle questions via a rest API.

## Running locally

Requires Go 1.24+.

```sh
go run ./cmd/server            # SQLite file grobr.db, port 8080
curl localhost:8080/healthz    # -> ok
```

Configuration (environment variables):

| Variable       | Default    | Meaning                                              |
|----------------|------------|------------------------------------------------------|
| `PORT`         | `8080`     | HTTP port                                            |
| `DB_DRIVER`    | `sqlite`   | `sqlite` or `postgres`                               |
| `DATABASE_URL` | `grobr.db` | SQLite file path, or a PostgreSQL URL (required for postgres) |
| `CORS_ALLOWED_ORIGINS` | `*` | Comma-separated browser origins allowed to call the API, e.g. `https://quiz.example.com` |

Migrations run automatically on startup.

## API

All responses are JSON. `{year}` is a quiz year such as `2026`, or `current` for the newest published quiz. Unpublished quizzes return 404. Correct answers and explanations are never included.

| Endpoint | Returns |
|----------|---------|
| `GET /api/v1/quizzes/{year}` | `{"year", "title", "description"}` |
| `GET /api/v1/quizzes/{year}/categories` | `[{"slug", "name", "description", "questionCount"}]` (only categories with questions in that quiz) |
| `GET /api/v1/quizzes/{year}/questions?category={slug}` | `[{"id", "category", "kind", "prompt", "points", "options": [{"id", "text"}]}]`; `category` is optional, `options` only for `multiple_choice` |
| `GET /healthz` | `ok` when the database is reachable |

Errors look like `{"error": "quiz not found"}` with a 4xx/5xx status.

Example:

```sh
curl localhost:8080/api/v1/quizzes/current/questions?category=math
```

## Data model

- **quizzes**: one per year (`year` is unique). Only `published` quizzes are served; the newest published one is the "current" quiz, so next year's quiz can be prepared in advance.
- **categories**: shared across years, identified by `slug` (e.g. `math`, `medicine`).
- **questions**: belong to a quiz and a category; `kind` is `multiple_choice` or `free_text`, with `points` and an optional `explanation`.
- **question_options**: answer options for multiple choice (with `is_correct`), or the accepted answers for free-text questions.

## Tests

```sh
go test ./...
# also against PostgreSQL (the test wipes the public schema of this database):
TEST_POSTGRES_URL='postgres://user:pass@localhost:5432/grobr_test?sslmode=disable' go test ./...
```

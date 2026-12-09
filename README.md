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

Migrations run automatically on startup.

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

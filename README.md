# grobr-app-backend
A backend, which serves riddle questions via a rest API.

## Running locally

Requires Go 1.26+ (older Go versions download it automatically).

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

## Docker and deployment

`docker compose up -d --build` runs the API with PostgreSQL (copy `.env.example` to `.env` first). See [DEPLOY.md](DEPLOY.md) for running it on a server with HTTPS, the yearly routine and backups.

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

## Adding a year's questions

Questions live in one YAML file per year under `questions/`. These files contain the answers, so only `example.yaml` is committed (the repository is public); keep your real files local. Start from [`questions/example.yaml`](questions/example.yaml), which shows every option:

- a **multiple-choice** question lists `options` and marks one or more with `correct: true`
- a **free-text** question lists the accepted `answers` instead
- `points` defaults to 1, and `explanation` is optional (never sent to players)
- categories are identified by `slug` and shared across years

```sh
cp questions/example.yaml questions/2026.yaml        # then edit it
go run ./cmd/import -check questions/2026.yaml       # validate only, no database needed
go run ./cmd/import questions/2026.yaml              # load into the database (same DB_DRIVER/DATABASE_URL as the server)
```

Importing replaces all questions of that year in one transaction, so you can fix a typo and simply import again. If the file has a problem, nothing is changed and every problem is listed. The quiz is only visible through the API once the file says `published: true`.

Don't re-import while the family is playing: question IDs change on every import.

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

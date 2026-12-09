-- +goose Up
CREATE TABLE quizzes (
    id          BIGSERIAL PRIMARY KEY,
    year        INTEGER NOT NULL UNIQUE,
    title       TEXT    NOT NULL,
    description TEXT    NOT NULL DEFAULT '',
    published   BOOLEAN NOT NULL DEFAULT FALSE,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE categories (
    id          BIGSERIAL PRIMARY KEY,
    slug        TEXT NOT NULL UNIQUE,
    name        TEXT NOT NULL,
    description TEXT NOT NULL DEFAULT ''
);

CREATE TABLE questions (
    id          BIGSERIAL PRIMARY KEY,
    quiz_id     BIGINT  NOT NULL REFERENCES quizzes(id) ON DELETE CASCADE,
    category_id BIGINT  NOT NULL REFERENCES categories(id) ON DELETE RESTRICT,
    position    INTEGER NOT NULL DEFAULT 0,
    kind        TEXT    NOT NULL CHECK (kind IN ('multiple_choice', 'free_text')),
    prompt      TEXT    NOT NULL,
    points      INTEGER NOT NULL DEFAULT 1 CHECK (points >= 0),
    explanation TEXT    NOT NULL DEFAULT ''
);
CREATE INDEX idx_questions_quiz_category ON questions(quiz_id, category_id, position);

CREATE TABLE question_options (
    id          BIGSERIAL PRIMARY KEY,
    question_id BIGINT  NOT NULL REFERENCES questions(id) ON DELETE CASCADE,
    position    INTEGER NOT NULL DEFAULT 0,
    text        TEXT    NOT NULL,
    is_correct  BOOLEAN NOT NULL DEFAULT FALSE
);
CREATE INDEX idx_question_options_question ON question_options(question_id, position);

-- +goose Down
DROP TABLE question_options;
DROP TABLE questions;
DROP TABLE categories;
DROP TABLE quizzes;

# Deploying the quiz API

The API ships as one Docker image (server + importer) and runs against PostgreSQL. The simplest setup is one small Linux server running `docker compose`, with Caddy in front for HTTPS. HTTPS matters: a frontend served over `https://` cannot call an `http://` API.

## 1. Try it locally with Docker

```sh
cp .env.example .env                 # set POSTGRES_PASSWORD
docker compose up -d --build
docker compose run --rm api-import questions/example.yaml
curl localhost:8080/healthz          # -> ok
```

`example.yaml` is unpublished, so `/api/v1/quizzes/current` returns 404 until you import a file with `published: true`.

## 2. Run it on a server

Any Linux VM with Docker works (for example a small VPS from Hetzner, DigitalOcean or Infomaniak; the smallest size is plenty for a family quiz).

1. Point a DNS record (e.g. `quiz-api.yourdomain.ch`) at the server's IP.
2. On the server, install Docker, then clone the repository:
   ```sh
   git clone https://github.com/timgrob/grobr-app-backend.git && cd grobr-app-backend
   cp .env.example .env
   ```
3. Edit `.env`: a long random `POSTGRES_PASSWORD`, `API_DOMAIN=quiz-api.yourdomain.ch`, and `CORS_ALLOWED_ORIGINS` set to the frontend's address (e.g. `https://quiz.yourdomain.ch`).
4. Start everything, with Caddy fetching the HTTPS certificate automatically:
   ```sh
   docker compose -f docker-compose.yml -f deploy/docker-compose.prod.yml up -d --build
   curl https://quiz-api.yourdomain.ch/healthz
   ```

The database lives in the `pgdata` Docker volume and survives restarts and rebuilds.

## 3. Each year

1. Write `questions/<year>.yaml` on your laptop and check it: `go run ./cmd/import -check questions/2026.yaml`.
2. Copy it to the server (it is not in git, see below): `scp questions/2026.yaml server:grobr-app-backend/questions/`
3. Import it with `docker compose run --rm api-import questions/2026.yaml`. Set `published: true` and import again when the quiz should go live.
4. Point the new frontend at the API.

To update the code: `git pull` and run the `up -d --build` command from step 2 again. Migrations run automatically on start.

**Why quiz files are not in git:** this repository is public, and the files contain the answers. `.gitignore` keeps every `questions/*.yaml` except `example.yaml` out of commits. Keep your real files somewhere private (or make the repository private).

## Backups

```sh
docker compose exec db pg_dump -U grobr grobr > backup-$(date +%F).sql
```

## Other hosting

Platforms such as Fly.io, Render or Railway can run the `Dockerfile` directly with a managed PostgreSQL. Set `DB_DRIVER=postgres`, `DATABASE_URL` (from the platform's database) and `CORS_ALLOWED_ORIGINS`; the platform provides HTTPS. Run imports there with their one-off command feature, e.g. `/app/import questions/2026.yaml`, after adding the file to the image or a volume.

## Settings

| Variable | Used by | Meaning |
|---|---|---|
| `POSTGRES_PASSWORD` | compose | Database password (required) |
| `POSTGRES_USER`, `POSTGRES_DB` | compose | Default `grobr` |
| `API_PORT` | compose | Host port for the API without Caddy (default 8080) |
| `API_DOMAIN` | prod compose | Domain Caddy gets a certificate for |
| `CORS_ALLOWED_ORIGINS` | API | Allowed frontend origins, comma-separated (default `*`) |
| `DB_DRIVER`, `DATABASE_URL`, `PORT` | API | Set by compose; set them yourself on other platforms |

# Star Tarot

The website for Star Tarot, where people book personal voice-note tarot readings. A visitor picks a package, writes their question, and sends it. The booking is saved in a database. Every 5 minutes a background job emails all new bookings to the owner as one CSV file, then deletes them from the database.

The site is mobile-first. It also has a free "card of the day" and a "pull a card" feature that lead people to ask a question.

## How it fits together

One Go binary runs two HTTP servers:

| Server   | Address               | What it does |
|----------|-----------------------|--------------|
| frontend | `0.0.0.0:$PORT`       | The public server. It serves the static Astro site embedded in the binary, adds security headers and a per-IP rate limit, and proxies `/api/*` to the backend. |
| backend  | `127.0.0.1:8081`      | Internal only. It handles `POST /api/contact` and `GET /api/healthz`. |

The code is a modular monolith: each folder under `backend/` is a module inside the same binary, not a separate service.

```
main.go                     starts both servers, the export job, and a clean shutdown
backend/
  config.yaml               backend config (env values come in as ${VAR})
  contact/                  booking form: validation, bot checks, rate limits, saving
  enquiry/
    repository/enquiry/     Repository interface, Mongo and Redis stores, weighted router
    export/                 cron job: read → CSV → email → delete, Redis lock
  site/content/content.yaml all site copy: prices, packages, USPs, socials, legal text
  testimonials/             testimonial screenshots
  shared/                   mailer (Gmail SMTP with failover), rate limiter, validation
frontend/
  config.yaml               public server config
  web/                      Astro 7 + Tailwind 4 site
cmd/exportsite/             writes content.yaml as JSON for the Astro build
```

## How bookings flow

1. **Saved, not emailed.** The form posts to `/api/contact`. After validation, bot checks and rate limits, the booking gets a ULID and is saved.
2. **Split between two stores.** Mongo gets 90% of bookings and Redis gets 10%, in an exact rotation (one Redis save in every ten). If the chosen store fails, the booking goes to the other one. The visitor only sees an error if both are down.
3. **Exported every 5 minutes.** A `robfig/cron` job reads everything that is waiting from both stores and builds a CSV. It emails the CSV to `OWNER_EMAIL`, along with a readable summary.
4. **Deleted only after the email is sent.** The job deletes exactly the rows it emailed. A booking that arrives during the export waits for the next run.
5. **Nothing waiting, no email.**

These rules keep it safe:

- **The email fails:** nothing is deleted, and the next run sends those bookings again.
- **A delete fails after the email was sent:** the job retries with backoff. Later runs keep deleting those rows without emailing them again.
- **The same booking is in both stores:** it appears once in the CSV, and both copies are deleted.
- **Two instances run at once** (during a deploy, say): a Redis lock lets only one of them export at a time.
- **A run crashes or overlaps another:** a crash never stops later runs, and overlapping runs are skipped.

The databases stay close to empty, so free tiers are enough. Use a Redis host that saves to disk (Upstash, for example). A host that only keeps data in memory can lose the Redis share of bookings if it restarts between exports.

## Running locally

You need Go 1.26+ and Node 22.23+.

```sh
cp .env.example .env        # then fill in the values below
go generate ./frontend      # export site content, install npm deps, build the Astro site
go run .                    # serves on http://localhost:$PORT
```

Run `go generate ./frontend` again after any change to `content.yaml` or to `frontend/web`, because the built site is embedded in the binary.

To work on the frontend with hot reload, keep `go run .` running for the API, and in a second terminal run the command below. The dev server forwards `/api` to `127.0.0.1:8080`, so keep `PORT=8080` while you do this.

```sh
cd frontend/web
npm run dev
```

### Environment variables

| Variable | What it is |
|----------|------------|
| `PORT` | Port for the public server. |
| `OWNER_EMAIL` | Where the CSV export emails go. |
| `MONGO_URI` | `mongodb://` or `mongodb+srv://` connection string. |
| `REDIS_URL` | `redis://` or `rediss://` URL. |
| `SMTP_SENDER_1_EMAIL`, `_USERNAME`, `_PASSWORD` | First Gmail account. The password is a Gmail app password. |
| `SMTP_SENDER_2_EMAIL`, `_USERNAME`, `_PASSWORD` | Second Gmail account, used in rotation and as a fallback. |

If any are missing, the app refuses to start and lists them all.

If a database can't be reached, the app still starts. It logs a warning and keeps retrying. If you use MongoDB Atlas, add the server's IP addresses to the cluster's Network Access list.

## Changing the site

Most changes need no code:

- **Copy, prices, packages, USPs, socials and legal text:** `backend/site/package/content/content.yaml`.
- **Mongo/Redis split, export interval, batch size, time zone:** the `enquiries` and `export` sections of `backend/config.yaml`.
- **Form rate limits:** the `rate_limits` section of `backend/config.yaml`.

Config is checked strictly at startup. For example, the weights must add up to 100, and `lock_ttl` must fit between `run_timeout` and `interval`.

## Tests

```sh
go vet ./...
go test -race ./...
```

The Mongo and Redis tests use real `mongo:8` and `redis:7` containers through testcontainers, and are skipped if Docker isn't running. This includes an end-to-end test that saves bookings, exports them, and checks that both stores end up empty.

```sh
cd frontend/web
npm run check          # astro check + Biome
npm test               # Vitest unit tests
npm run build
npx playwright test    # iPhone 13 and Pixel 7 end-to-end tests
```

Stop any local server before running Playwright, because it starts its own.

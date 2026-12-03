# Shipping a binary

`rip build` turns your project into one static binary. The server you run it on needs no Go, no `rip` and no source code.

```console
$ rip build
$ ./dist/shop
READY. listening on :8080
```

## Options

```sh
rip build                              # dist/<name from rip.json>
rip build -o app                       # pick the output path
rip build --os linux --arch arm64      # cross-compile
rip build --os windows --arch amd64
```

`--os` and `--arch` accept anything Go supports. Builds always use `CGO_ENABLED=0`, `-trimpath` and `-ldflags "-s -w"`, so the binary is static and stripped.

The Go that `rip` generates is written to `.rip/build/` in your project, if you want to read it.

## Configuration at runtime

The binary reads its settings from the environment:

| Variable | Used for |
|---|---|
| `PORT` | The port when `SERVE` has none. Default `8080`. |
| `RIP_MAX_BODY_BYTES` | The request body cap. Default 1 MB. |
| `RIP_ENV` | Set to `production` to stop the binary loading `.env`. |
| `DATABASE_URL` | Whatever your program passes to `DBCONNECT ENV("DATABASE_URL", ...)`, and the database `rip migrate` uses. |

Your own settings come from `ENV("NAME", "default")`, or `ENVREQUIRE("NAME")` to stop at startup when one is missing.

## Migrations

Put numbered SQL files in `migrations/` and apply them before you start the new binary:

```sh
DATABASE_URL=postgres://... rip migrate
```

Applied migrations are recorded in a `_rip_migrations` table, so running it again only applies new ones.

## Docker

`rip new` gives every project a `Dockerfile` like this one: build with Go, ship only the binary on a distroless base.

```dockerfile
# Build stage: BASIC → Go → one static binary.
FROM golang:1.26 AS build
RUN go install github.com/Emmanuelmelvin/rest-in-peace/cmd/rip@latest
WORKDIR /src
COPY . .
RUN rip build --os linux --arch amd64 -o /out/app

# Run stage: just the binary.
FROM gcr.io/distroless/static-debian12
COPY --from=build /out/app /app
ENV PORT=8080
EXPOSE 8080
USER nonroot:nonroot
ENTRYPOINT ["/app"]
```

```sh
docker build -t shop .
docker run -p 8080:8080 -e DATABASE_URL=... shop
```

For a full setup with Postgres, see [`deploy/invoicing/docker-compose.yml`](https://github.com/Emmanuelmelvin/rest-in-peace/tree/main/deploy/invoicing).

## Plain server

No container needed. Build for the server's platform and copy the file:

```sh
rip build --os linux --arch amd64 -o shop
scp shop you@server:/srv/shop/
ssh you@server 'RIP_ENV=production PORT=8080 /srv/shop/shop'
```

Run it under systemd, or whatever supervisor you already use.

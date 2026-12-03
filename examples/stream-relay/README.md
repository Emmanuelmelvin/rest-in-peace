# stream-relay

Two streaming routes (Requirement 19):

- `GET /export.ndjson` streams the `events` table as NDJSON with `STREAMLINE`, 500 rows per query, so memory stays flat on large tables.
- `GET /relay` opens the SSE stream at `RELAY_UPSTREAM_URL` with `FETCHOPEN`, reads it with `FETCHNEXT` and re-sends each event with `SSESEND`.

Both need the `x-api-key` header (`API_KEY`). The upstream URL and optional bearer token come from `RELAY_UPSTREAM_URL` and `RELAY_UPSTREAM_TOKEN`; without a URL, `/relay` answers `503`.

```
cd examples/stream-relay && rip test
curl -N -H "x-api-key: $API_KEY" localhost:8080/export.ndjson
curl -N -H "x-api-key: $API_KEY" localhost:8080/relay
```

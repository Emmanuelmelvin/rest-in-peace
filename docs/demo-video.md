# Demo video: shot list and script (task 6.4)

**Target:** 2:45, under the 3:00 limit with room to spare. Upload to YouTube as **Public** or **Unlisted** (not Private, or judges can't open it), then put the link in Devpost and the README.

**The story in one line:** a 1975 language, raised from the grave, now running real backends, and built spec-first with Kiro.

The narration is about 400 words, comfortable at a normal pace. Each scene's words are written to fit its time.

## Before you record

- **Install a fresh `rip`.** The one in `~\go\bin` is from 30 Nov and doesn't have the realtime built-ins (`SUBSCRIBE`, `PUBLISH`, `SSEHOLD`…), so the live-orders scene would fail. Run the installer from scene 2 (it also makes a good shot), then check that `rip version` says `v0.1.0` or later.
- **Start the playground** (scenes 5 and 6) and leave it running. Its first build is slow:
  ```powershell
  docker build -f deploy/playground.Dockerfile -t rip-playground .
  docker run -p 8090:8090 rip-playground
  ```
  Open <http://localhost:8090> and click RUN once on any sample, so the first compile isn't on camera.
- **Prepare the live-orders example** (scene 4):
  ```powershell
  cd examples/live-orders
  copy .env.example .env
  rip migrate
  ```
  Delete `live-orders.db` afterwards if you want an empty board on camera, then run `rip migrate` again.
- **Make a scratch folder for `rip new`** (scene 2), outside the repo.
- **Use a large terminal font** (18 pt or more), a dark theme, and close other tabs and notifications. Record at 1080p.
- **Have Kiro open** on the repo with `.kiro/` expanded in the tree (scene 7).

## Scenes

| # | Time | On screen | Say |
|---|---|---|---|
| 1 | 0:00–0:15 | The README banner, then `examples/hello-classic.bas` in an editor (`ROUTE GET "/hello" GOSUB 100`, `SERVE`, `RESPOND`), then a terminal: `rip run examples/hello-classic.bas` prints `READY.`, and `curl localhost:8080/hello` returns `{"message":"HELLO WORLD"}` | "This is BASIC. Line numbers, GOSUB, a READY prompt. And it's a web server. This is REST in Peace: BASIC, raised from the grave for backend work." |
| 2 | 0:15–0:35 | `irm …/install.ps1 \| iex`, `rip version`, then `rip new shop`, `cd shop`, `rip dev` (shows `READY. listening on :8080`), `curl localhost:8080/hello` | "One line installs it. `rip new` gives you a project, and `rip dev` rebuilds every time you save. Under the hood, rip compiles BASIC to Go, so what you ship is one static binary." |
| 3 | 0:35–1:05 | The "A real API in 20 lines" program from the README in an editor: zoom on `DECIMAL`, `SQLONE … $1`, `USE RATELIMIT(120)`. Then the three curls from the README: 201 with `"fee":"214.99"`, `NO ONE IS BURIED HERE`, `A SOUL NEEDS A NAME`. Then `rip test` with 2 PASSED | "A real API: SQLite or Postgres, parameterized SQL, exact money math with DECIMAL, rate limiting in one line. Errors come back as clean JSON, never a Go stack trace. And the tests are BASIC too: they call the app in process, no mocks." |
| 4 | 1:05–1:35 | `examples/live-orders`: `rip run`, two browser windows side by side on <http://localhost:8080>. Place an order from one window's form, and it appears in both. Then `curl -X POST localhost:8080/orders -H "content-type: application/json" -d '{"item":"Coffin, oak","quantity":2}'` and show `"listeners": 2`, and the log line `ORDER CREATED … "listeners":2` | "Realtime is just functions. SUBSCRIBE to a topic, SSEHOLD, and every PUBLISH reaches every open page. No new syntax: Server-Sent Events, streamed responses and WebSockets are 24 built-ins." Then show `LiveOrders` in `main.bas`: it's four lines. |
| 5 | 1:35–1:55 | The playground at <http://localhost:8090>: the CRT theme, pick **GOTO Hell**, RUN, open `/hell` in the request tester. It waits, then shows `508 TRAPPED IN AN ETERNAL GOTO LOOP`. Then `/heaven` shows `STILL ALIVE` | "The playground runs every program in its own sandbox, with memory and time limits. An infinite GOTO loop doesn't take the server down. It gets what it deserves." |
| 6 | 1:55–2:05 | Playground sample **Live Ticker (SSE)**, RUN, and the stream panel filling with events | "And streams work there too, live in the request tester." |
| 7 | 2:05–2:35 | Kiro with `.kiro/specs/rip-basic/`: scroll `requirements.md` to Requirement 20, then `tasks.md` with the **[Kiro]** tags, then `steering/security.md`. Then a terminal: `git log --format="%an  %s" --author="Kiro Agent" -12`. Then `docs/kiro.md` scrolled to "The realtime wave" | "We built it spec-first in Kiro. Requirements in EARS form, a design, tasks, and steering that says: never invent syntax, never leak an error. For realtime we went further: one spec, twenty tracks, twenty Kiro agents building at the same time, each owning its own files. About 11,600 lines, all merged, with CI green. Every agent's log is in docs/kiro.md." |
| 8 | 2:35–2:50 | `rip build` in the shop project, `dir dist` showing one file of about 11 MB. Then the README benchmark table (6,668 req/s against 6,414 for plain Go). End card: the repo URL `github.com/Emmanuelmelvin/rest-in-peace` and `READY.` | "One binary, about nine megabytes of memory at idle, and level with hand-written Go on a single core. Your first programming language just got a job in production. READY." |

## Optional shot for scene 7

Kiro's `rip-check-on-bas-save` hook firing. In any `.bas` file, write a query that concatenates `QUERY("q")` into SQL and save it. The hook reports `?INJECTION RISK WARNING … use $1 placeholders`. Five seconds of this shows the hooks working better than describing them. If you use it, cut the `git log` shot to make room.

## Tips

- Record each scene as its own clip, then cut them together. Retakes are much easier that way.
- Record the voice separately, over the finished cut, if your microphone picks up typing.
- Speed up the slow parts (builds and installs) to 2× or 4× in the edit rather than cutting them out, so it's clear nothing was faked.
- Captions help judges who watch with the sound off. YouTube's auto-captions are fine once you fix "rip" and "GOSUB".
- Title idea: **REST in Peace: BASIC, raised from the grave for production backends (Kiroween 2026)**.

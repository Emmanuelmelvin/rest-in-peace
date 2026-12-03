---
layout: home
title: RIP BASIC
titleTemplate: REST in Peace

hero:
  name: RIP BASIC
  text: BASIC, raised from the grave for production backends.
  tagline: Routes, JSON, Postgres and SQLite, exact money math and tests, in a language you could read when you were nine. It compiles to one static Go binary.
  image:
    src: /favicon.svg
    alt: A tombstone that reads RIP
  actions:
    - theme: brand
      text: Install rip
      link: /guide/install
    - theme: alt
      text: Quick start
      link: /guide/quick-start
    - theme: alt
      text: Language reference
      link: /language

features:
  - icon: ⚡
    title: Native Go underneath
    details: rip compiles your .bas files to Go. One ~10 MB static binary that idles at ~9 MB of RAM and keeps pace with hand-written net/http.
  - icon: 💰
    title: Money math that adds up
    details: DECIMAL is exact and goes out as a JSON string that keeps its scale. Never 64.47000000001.
  - icon: 🗄️
    title: SQL that rolls back on its own
    details: Postgres and SQLite with $1 placeholders, TRANSACTION blocks, migrations, and a compile-time check that stops SQL injection.
  - icon: 🔌
    title: Every Go package is a library
    details: IMPORT strings FROM GO "strings". The standard library and anything on GitHub, with Go errors you can CATCH.
  - icon: 🧪
    title: Tests in BASIC
    details: TEST, EXPECT and REQUEST call your app in-process. No port, no mocks, no extra runner. rip test runs them on SQLite in memory.
  - icon: 💀
    title: Errors in BASIC, never a stack trace
    details: Every compiler and runtime error points at your .bas file and line, and says what to do about it.
---

## This is a web server

```basic
10 ROUTE GET "/hello" GOSUB 100
20 SERVE
100 RESPOND 200, {"message": "HELLO WORLD"}
```

```console
$ rip run hello.bas
READY. listening on :8080

$ curl localhost:8080/hello
{"message":"HELLO WORLD"}
```

Line numbers are optional. Most people write the structured style, and the `GOTO` style still compiles to a real Go `goto`.

## Get it

You need [Go 1.26+](https://go.dev/dl/) on the machine you build on. The binaries you ship need nothing.

```sh
go install github.com/Emmanuelmelvin/rest-in-peace/cmd/rip@latest
rip new shop && cd shop
rip dev
```

[Full install instructions →](/guide/install)

<p class="rip-ready">READY.</p>

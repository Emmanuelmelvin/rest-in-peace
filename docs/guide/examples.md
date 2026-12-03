# Examples

Each of these is in [`examples/`](https://github.com/Emmanuelmelvin/rest-in-peace/tree/main/examples) in the repository. Clone it to run them:

```sh
git clone https://github.com/Emmanuelmelvin/rest-in-peace.git
cd rest-in-peace
```

## Invoicing API

[`examples/invoicing`](https://github.com/Emmanuelmelvin/rest-in-peace/tree/main/examples/invoicing): `DECIMAL` totals, a Postgres `TRANSACTION`, `APIKEY` auth, migrations, tests and a distroless `Dockerfile`. It's split across two modules, `main.bas` and `billing.bas`.

```sh
cd examples/invoicing
rip test
```

## URL shortener

[`examples/url-shortener`](https://github.com/Emmanuelmelvin/rest-in-peace/tree/main/examples/url-shortener): `302` redirects, click counting, route groups, `RATELIMIT`, and Go's `net/url` and `regexp` used from BASIC.

```sh
cd examples/url-shortener
rip test
```

## Classic to-do API

[`examples/classic-todo.bas`](https://github.com/Emmanuelmelvin/rest-in-peace/blob/main/examples/classic-todo.bas): a full CRUD API written in 1975 style, with line numbers, `GOSUB` and `GOTO`.

```sh
rip run examples/classic-todo.bas
```

## Hello, two ways

[`examples/hello.bas`](https://github.com/Emmanuelmelvin/rest-in-peace/blob/main/examples/hello.bas) and [`examples/hello-classic.bas`](https://github.com/Emmanuelmelvin/rest-in-peace/blob/main/examples/hello-classic.bas): the same server in structured and classic style.

```sh
rip run examples/hello.bas
```

## GOTO hell

[`examples/goto-hell.bas`](https://github.com/Emmanuelmelvin/rest-in-peace/blob/main/examples/goto-hell.bas): an infinite `GOTO` loop, so you can watch the loop guard catch it.

```sh
rip run examples/goto-hell.bas
```

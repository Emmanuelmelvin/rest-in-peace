# Install

`rip` is a compiler: it turns your BASIC into Go and then runs `go build`. So you need two things on the machine where you write and build code:

1. **Go 1.26 or newer**
2. **The `rip` CLI**

The binaries `rip build` makes are fully static. The servers you deploy them to need no Go, no `rip` and no source code.

## 1. Install Go

Download Go 1.26+ from [go.dev/dl](https://go.dev/dl/) and run the installer, or use your package manager:

::: code-group

```powershell [Windows]
winget install GoLang.Go
```

```sh [macOS]
brew install go
```

```sh [Linux]
# Pick the current 1.26.x release from go.dev/dl
curl -LO https://go.dev/dl/go1.26.0.linux-amd64.tar.gz
sudo rm -rf /usr/local/go && sudo tar -C /usr/local -xzf go1.26.0.linux-amd64.tar.gz
export PATH=$PATH:/usr/local/go/bin
```

:::

Check it:

```sh
go version
# go version go1.26.0 ...
```

## 2. Install rip

```sh
go install github.com/Emmanuelmelvin/rest-in-peace/cmd/rip@latest
```

This builds `rip` and puts it in Go's bin directory. Make sure that directory is on your `PATH`:

::: code-group

```powershell [Windows]
# Usually %USERPROFILE%\go\bin. The Go installer adds it for you;
# open a new terminal after installing.
$env:Path -split ';' | Select-String 'go\\bin'
```

```sh [macOS / Linux]
# Usually ~/go/bin. Add this to ~/.zshrc or ~/.bashrc:
export PATH="$PATH:$(go env GOPATH)/bin"
```

:::

## 3. Check it works

```sh
rip version
# rip v0.x.x (linux/amd64)
```

Then write the smallest server there is:

```basic
ROUTE GET "/hello" CALL Hello
SERVE

FUNCTION Hello(req)
  RETURN {"message": "HELLO WORLD"}
END FUNCTION
```

```console
$ rip run hello.bas
READY. listening on :8080
```

Open <http://localhost:8080/hello> and you're done. Next: the [quick start](/guide/quick-start).

## Updating

Run the same command again. `@latest` picks up the newest version:

```sh
go install github.com/Emmanuelmelvin/rest-in-peace/cmd/rip@latest
```

## From source

To work on `rip` itself, or to try the newest code on `main`:

```sh
git clone https://github.com/Emmanuelmelvin/rest-in-peace.git
cd rest-in-peace
go run ./cmd/rip run examples/hello.bas   # run without installing
go install ./cmd/rip                      # or install this checkout
go test ./...
```

## Troubleshooting

**`rip: command not found`** — Go's bin directory isn't on your `PATH`. See step 2, then open a new terminal.

**`go` not found when running `rip run` or `rip build`** — `rip` calls the Go toolchain to compile. Install Go (step 1) and make sure `go version` works in the same terminal.

**The first build is slow** — The first `rip run` downloads and compiles the runtime's Go dependencies (the SQLite and Postgres drivers among them). Later builds use Go's build cache and are fast.

**A Go package you `IMPORT` can't be found** — The standard library works as is. For a third-party package, run `go get <module>` in your project directory first so it's in the project's `go.mod`.

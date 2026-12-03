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

The install script downloads the latest release for your OS and CPU, checks its SHA-256 against the release's `checksums.txt`, and tells you if Go is missing.

::: code-group

```sh [macOS / Linux]
curl -fsSL https://raw.githubusercontent.com/Emmanuelmelvin/rest-in-peace/main/install.sh | sh
```

```powershell [Windows]
irm https://raw.githubusercontent.com/Emmanuelmelvin/rest-in-peace/main/install.ps1 | iex
```

:::

- On macOS and Linux, `rip` goes in `~/.local/bin`. If that isn't on your `PATH`, the script prints the line to add to your shell profile.
- On Windows, `rip.exe` goes in `%LOCALAPPDATA%\Programs\rip`, and that folder is added to your user `PATH`. Open a new terminal afterwards.

You can change what it does with environment variables:

| Variable | |
|---|---|
| `RIP_VERSION` | A release tag such as `v0.1.0`. Default: the latest release. |
| `RIP_INSTALL_DIR` | Where to put `rip`. |
| `RIP_NO_MODIFY_PATH` | Windows only: set to `1` to leave your `PATH` alone. |

```sh
curl -fsSL https://raw.githubusercontent.com/Emmanuelmelvin/rest-in-peace/main/install.sh | RIP_VERSION=v0.1.0 sh
```

Prefer to read a script before you run it? Download [`install.sh`](https://github.com/Emmanuelmelvin/rest-in-peace/blob/main/install.sh) or [`install.ps1`](https://github.com/Emmanuelmelvin/rest-in-peace/blob/main/install.ps1), or grab an archive from the [releases page](https://github.com/Emmanuelmelvin/rest-in-peace/releases) yourself. Each release has Linux, macOS and Windows builds for amd64 and arm64.

### Or with Go

```sh
go install github.com/Emmanuelmelvin/rest-in-peace/cmd/rip@latest
```

This builds `rip` from source and puts it in Go's bin directory. Make sure that directory is on your `PATH`:

::: code-group

```sh [macOS / Linux]
# Usually ~/go/bin. Add this to ~/.zshrc or ~/.bashrc:
export PATH="$PATH:$(go env GOPATH)/bin"
```

```powershell [Windows]
# Usually %USERPROFILE%\go\bin. The Go installer adds it for you;
# open a new terminal after installing.
$env:Path -split ';' | Select-String 'go\\bin'
```

:::

## 3. Check it works

```sh
rip version
# rip v0.1.0 (linux/amd64)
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

Run the same install command again. It replaces `rip` with the latest release, or the one in `RIP_VERSION`. If you installed with Go, run `go install …@latest` again.

To see what you have:

```sh
rip version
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

**`rip: command not found`** — The install directory isn't on your `PATH` (`~/.local/bin` from the script, Go's bin directory from `go install`). See step 2, then open a new terminal.

**`?INSTALL ERROR — checksum mismatch`** — The download was corrupted or changed in transit. Run the script again; if it keeps happening, open an issue.

**`go` not found when running `rip run` or `rip build`** — `rip` calls the Go toolchain to compile. Install Go (step 1) and make sure `go version` works in the same terminal.

**The first build is slow** — The first `rip run` downloads and compiles the runtime's Go dependencies (the SQLite and Postgres drivers among them). Later builds use Go's build cache and are fast.

**A Go package you `IMPORT` can't be found** — The standard library works as is. For a third-party package, run `go get <module>` in your project directory first so it's in the project's `go.mod`.

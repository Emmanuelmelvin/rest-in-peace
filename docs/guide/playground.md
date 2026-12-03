# The playground

The playground is a CRT-themed web editor: write BASIC, click **RUN**, and get a live URL for your server, with a log panel and a request tester.

There's no public instance yet. You can run your own with Docker from a clone of the repository:

```sh
git clone https://github.com/Emmanuelmelvin/rest-in-peace.git
cd rest-in-peace
docker build -f deploy/playground.Dockerfile -t rip-playground .
docker run -p 8090:8090 rip-playground
```

Then open <http://localhost:8090>.

## How it's sandboxed

The playground host compiles each program with the same compiler as the CLI, so it needs Go in its image. Each program then runs as its own process with:

- a 128 MB memory cap,
- a 5-second limit per request,
- compiled-in loop guards.

A request that runs too long gets this:

```text
508 {"error": "TRAPPED IN AN ETERNAL GOTO LOOP"}
```

The host holds no secrets. Programs expire after 7 days. For anything real, use the CLI.

import { useCallback, useEffect, useRef, useState } from "react";
import "./tester.css";

// Requirement 21.6: the request tester shows SSE events as they arrive and
// offers a WebSocket console. The pure helpers below are exported so they can
// be tested without a browser.

export type StreamKind = "sse" | "ws";

export type StreamHint = { kind: StreamKind; path: string };

export type SSEEvent = { event: string; data: string; id: string };

type Line = {
  key: number;
  dir: "in" | "out" | "info";
  text: string;
  tag?: string;
};

// The playground closes a stream after 60 seconds (Requirement 21.6).
export const STREAM_LIMIT_SECONDS = 60;
// Keep the console bounded so a chatty program cannot grow the page forever.
export const MAX_LINES = 500;

/**
 * Finds the first ROUTE whose handler function uses a realtime built-in, and
 * says whether it is an SSE route or a WebSocket route. Returns null when the
 * program has no such route.
 */
export function detectStreamHint(code: string): StreamHint | null {
  const routes: { path: string; fn: string }[] = [];
  const bodies = new Map<string, string[]>();
  let groupPrefix = "";
  let current: string | null = null;

  for (const raw of code.split(/\r?\n/)) {
    const line = raw.trim();
    if (!line || line.startsWith("'") || /^REM\b/i.test(line)) continue;

    const group = line.match(/^ROUTE\s+GROUP\s+"([^"]+)"/i);
    if (group) {
      groupPrefix = group[1].replace(/\/+$/, "");
      continue;
    }
    if (/^END\s+GROUP\b/i.test(line)) {
      groupPrefix = "";
      continue;
    }
    const route = line.match(/^ROUTE\s+(?:GET|POST|PUT|PATCH|DELETE)\s+"([^"]+)"\s+CALL\s+([A-Za-z_][A-Za-z0-9_]*)/i);
    if (route) {
      const p = route[1].startsWith("/") ? route[1] : `/${route[1]}`;
      routes.push({ path: `${groupPrefix}${p}`, fn: route[2].toLowerCase() });
      continue;
    }
    const fn = line.match(/^(?:FUNCTION|SUB)\s+([A-Za-z_][A-Za-z0-9_]*)/i);
    if (fn) {
      current = fn[1].toLowerCase();
      bodies.set(current, []);
      continue;
    }
    if (/^END\s+(?:FUNCTION|SUB)\b/i.test(line)) {
      current = null;
      continue;
    }
    if (current) bodies.get(current)?.push(line);
  }

  for (const r of routes) {
    const body = (bodies.get(r.fn) ?? []).join("\n");
    if (/\bWSACCEPT\s*\(/i.test(body)) return { kind: "ws", path: r.path };
    if (/\b(?:SSESTART|SSESEND|SSEHOLD)\s*\(/i.test(body)) return { kind: "sse", path: r.path };
  }
  return null;
}

function joinUrl(baseUrl: string, path: string): string {
  const p = path.trim();
  const rel = !p ? "/" : p.startsWith("/") ? p : `/${p}`;
  return `${baseUrl.replace(/\/+$/, "")}${rel}`;
}

/** Turns the program's http(s) base URL into the ws(s) URL of a path. */
export function buildWsUrl(baseUrl: string, path: string): string {
  const u = new URL(joinUrl(baseUrl, path), window.location.origin);
  u.protocol = u.protocol === "https:" ? "wss:" : "ws:";
  return u.toString();
}

/** Builds the http(s) URL of an SSE path. */
export function buildSseUrl(baseUrl: string, path: string): string {
  return new URL(joinUrl(baseUrl, path), window.location.origin).toString();
}

/**
 * Incremental Server-Sent Events parser. Feed it text as it arrives with
 * push(); it calls onEvent for each complete event. Handles LF, CRLF and CR
 * line ends, comment lines (": ping"), multi-line data and the "event",
 * "id" and "retry" fields. Fields it does not know are ignored.
 */
export function createSSEParser(onEvent: (e: SSEEvent) => void) {
  let buf = "";
  let event = "";
  let data: string[] = [];
  let hasData = false;
  let id = "";

  function handleLine(line: string) {
    if (line === "") {
      if (hasData) onEvent({ event: event || "message", data: data.join("\n"), id });
      event = "";
      data = [];
      hasData = false;
      return;
    }
    if (line.startsWith(":")) return;
    const i = line.indexOf(":");
    const field = i < 0 ? line : line.slice(0, i);
    let value = i < 0 ? "" : line.slice(i + 1);
    if (value.startsWith(" ")) value = value.slice(1);
    if (field === "event") event = value;
    else if (field === "data") {
      data.push(value);
      hasData = true;
    } else if (field === "id" && !value.includes("\0")) id = value;
  }

  return {
    push(chunk: string) {
      buf += chunk;
      // A trailing CR may be the first half of a CRLF; wait for the next chunk.
      const held = buf.endsWith("\r") ? "\r" : "";
      const text = held ? buf.slice(0, -1) : buf;
      const parts = text.split(/\r\n|\r|\n/);
      buf = (parts.pop() ?? "") + held;
      for (const p of parts) handleLine(p);
    },
  };
}

/** Formats a WebSocket close code the way the console shows it. */
export function describeClose(code: number, reason: string): string {
  const names: Record<number, string> = {
    1000: "NORMAL",
    1001: "GOING AWAY",
    1003: "BINARY NOT ALLOWED",
    1008: "POLICY VIOLATION",
    1009: "MESSAGE TOO BIG",
    1011: "SERVER ERROR",
  };
  const name = names[code];
  const tail = reason ? ` ${reason}` : "";
  return `CLOSED ${code}${name ? ` (${name})` : ""}${tail}`;
}

type Props = {
  baseUrl: string | null;
  code: string;
  disabled?: boolean;
};

export function StreamPanel({ baseUrl, code, disabled }: Props) {
  const hint = detectStreamHint(code);
  const [kind, setKind] = useState<StreamKind>(hint?.kind ?? "sse");
  const [path, setPath] = useState(hint?.path ?? "/");
  const [lines, setLines] = useState<Line[]>([]);
  const [open, setOpen] = useState(false);
  const [message, setMessage] = useState("");
  const [elapsed, setElapsed] = useState(0);

  const keyRef = useRef(0);
  const abortRef = useRef<AbortController | null>(null);
  const wsRef = useRef<WebSocket | null>(null);
  const listRef = useRef<HTMLDivElement>(null);

  const hintKind = hint?.kind;
  const hintPath = hint?.path;
  useEffect(() => {
    if (hintKind && hintPath) {
      setKind(hintKind);
      setPath(hintPath);
    }
  }, [hintKind, hintPath]);

  const add = useCallback((dir: Line["dir"], text: string, tag?: string) => {
    setLines((prev) => {
      const next = [...prev, { key: ++keyRef.current, dir, text, tag }];
      return next.length > MAX_LINES ? next.slice(next.length - MAX_LINES) : next;
    });
  }, []);

  const disconnect = useCallback(() => {
    abortRef.current?.abort();
    abortRef.current = null;
    wsRef.current?.close(1000);
    wsRef.current = null;
  }, []);

  // Close any open stream when the program changes or the panel unmounts.
  useEffect(() => disconnect, [baseUrl, disconnect]);

  useEffect(() => {
    const el = listRef.current;
    if (el) el.scrollTop = el.scrollHeight;
  }, [lines]);

  // Count seconds while open, so the 60 s limit is visible.
  useEffect(() => {
    if (!open) return;
    const started = Date.now();
    setElapsed(0);
    const t = window.setInterval(() => setElapsed(Math.floor((Date.now() - started) / 1000)), 1000);
    return () => window.clearInterval(t);
  }, [open]);

  const connectSSE = useCallback(
    async (url: string) => {
      const ctl = new AbortController();
      abortRef.current = ctl;
      setOpen(true);
      add("info", `OPENING ${url}`);
      let count = 0;
      try {
        const res = await fetch(url, {
          headers: { accept: "text/event-stream" },
          signal: ctl.signal,
        });
        const type = res.headers.get("content-type") ?? "";
        if (!res.ok || !type.includes("text/event-stream") || !res.body) {
          const text = await res.text().catch(() => "");
          add("info", `?NOT AN EVENT STREAM — HTTP ${res.status} ${text.slice(0, 200)}`);
          return;
        }
        add("info", `OPEN ${res.status}`);
        const parser = createSSEParser((e) => {
          count++;
          add("in", e.data, e.id ? `${e.event} #${e.id}` : e.event);
        });
        const reader = res.body.getReader();
        const decoder = new TextDecoder();
        for (;;) {
          const { done, value } = await reader.read();
          if (done) break;
          parser.push(decoder.decode(value, { stream: true }));
        }
        add("info", `STREAM ENDED BY SERVER (${count} EVENTS)`);
      } catch (err) {
        if (ctl.signal.aborted) add("info", `CLOSED BY YOU (${count} EVENTS)`);
        else add("info", `?NETWORK ERROR — ${String(err)}`);
      } finally {
        if (abortRef.current === ctl) abortRef.current = null;
        setOpen(false);
      }
    },
    [add],
  );

  const connectWS = useCallback(
    (url: string) => {
      let count = 0;
      add("info", `OPENING ${url}`);
      let ws: WebSocket;
      try {
        ws = new WebSocket(url);
      } catch (err) {
        add("info", `?NETWORK ERROR — ${String(err)}`);
        return;
      }
      wsRef.current = ws;
      setOpen(true);
      ws.onopen = () => add("info", "OPEN");
      ws.onmessage = (ev) => {
        count++;
        add("in", typeof ev.data === "string" ? ev.data : "(BINARY MESSAGE)");
      };
      ws.onerror = () => add("info", "?NETWORK ERROR — WEBSOCKET FAILED");
      ws.onclose = (ev) => {
        add("info", `${describeClose(ev.code, ev.reason)} (${count} MESSAGES)`);
        if (wsRef.current === ws) wsRef.current = null;
        setOpen(false);
      };
    },
    [add],
  );

  function connect() {
    if (!baseUrl || open || disabled) return;
    disconnect();
    if (kind === "sse") void connectSSE(buildSseUrl(baseUrl, path));
    else connectWS(buildWsUrl(baseUrl, path));
  }

  function send() {
    const ws = wsRef.current;
    if (!ws || ws.readyState !== WebSocket.OPEN || message === "") return;
    ws.send(message);
    add("out", message);
    setMessage("");
  }

  const canConnect = !!baseUrl && !open && !disabled;

  return (
    <section className="tester stream-panel" aria-label="Live stream tester">
      <div className="tester-header">
        <h2>LIVE STREAM</h2>
        <span className="tester-hint">
          {open
            ? `OPEN ${elapsed}s OF ${STREAM_LIMIT_SECONDS}s`
            : `STREAMS CLOSE AFTER ${STREAM_LIMIT_SECONDS}s IN THE PLAYGROUND`}
        </span>
      </div>

      <div className="tester-row">
        <select
          aria-label="Stream type"
          value={kind}
          disabled={open}
          onChange={(e) => setKind(e.target.value as StreamKind)}
        >
          <option value="sse">SSE</option>
          <option value="ws">WEBSOCKET</option>
        </select>
        <input
          className="tester-path"
          type="text"
          aria-label="Stream path"
          value={path}
          disabled={open}
          onChange={(e) => setPath(e.target.value)}
          placeholder="/ticker"
        />
        {open ? (
          <button type="button" onClick={disconnect}>
            DISCONNECT
          </button>
        ) : (
          <button type="button" onClick={connect} disabled={!canConnect}>
            CONNECT
          </button>
        )}
        <button type="button" onClick={() => setLines([])} disabled={lines.length === 0}>
          CLEAR
        </button>
      </div>

      <div className="stream-list" ref={listRef} role="log" aria-live="polite" aria-label="Stream events">
        {lines.length === 0 && (
          <div className="log-line-dim">
            {baseUrl ? "CONNECT TO WATCH THE STREAM." : "CLICK RUN, THEN CONNECT."}
          </div>
        )}
        {lines.map((l) => (
          <div key={l.key} className={`stream-line stream-${l.dir}`}>
            {l.dir === "out" ? "→ " : l.dir === "in" ? "← " : "· "}
            {l.tag && <span className="stream-tag">[{l.tag}] </span>}
            {l.text}
          </div>
        ))}
      </div>

      {kind === "ws" && (
        <form
          className="tester-row stream-send"
          onSubmit={(e) => {
            e.preventDefault();
            send();
          }}
        >
          <input
            className="tester-path"
            type="text"
            aria-label="WebSocket message"
            value={message}
            onChange={(e) => setMessage(e.target.value)}
            placeholder="TYPE A MESSAGE"
            disabled={!open}
          />
          <button type="submit" disabled={!open || message === ""}>
            SEND
          </button>
        </form>
      )}
    </section>
  );
}

// HTTP over the unix socket (Caddy strips the deployment prefix, so the
// app sees clean paths). Routes:
//   GET  /healthz, /info, /openapi.json (platform contract)
//   POST /sessions (open a session; id == thread_id)
//   POST /sessions/:id/turns {delta} (one counter step, returns {count})
//   GET  /sessions/:id/state (checkpoint count projection, {} when fresh)

import { createServer, type IncomingMessage, type ServerResponse } from "node:http";
import { readFileSync } from "node:fs";
import { randomUUID } from "node:crypto";
import { fileURLToPath } from "node:url";
import { dirname, join } from "node:path";
import {
  ensureSession,
  openDb,
  sessionExists,
} from "./db.js";
import { loadEnv, log } from "./env.js";
import { buildGraph, type CoreGraph, type GraphStep } from "./graph.js";

const HERE = dirname(fileURLToPath(import.meta.url));
// dist/*.js at runtime (rootDir src), src/*.ts under type stripping:
// openapi.json lives in gen/ next to src/ and dist/ either way.
const SPEC_CANDIDATES = [join(HERE, "..", "gen", "openapi.json"), "/nonexistent"];

function loadSpec(): string {
  for (const p of SPEC_CANDIDATES) {
    try {
      return readFileSync(p, "utf8");
    } catch {
      // next
    }
  }
  return '{"openapi":"3.0.3","info":{"title":"langchain api","version":"0.0.0"},"paths":{}}';
}

const MAX_BODY = 1_048_576;

function readBody(req: IncomingMessage): Promise<string> {
  return new Promise((resolve, reject) => {
    const chunks: Buffer[] = [];
    let size = 0;
    req.on("data", (c: Buffer) => {
      size += c.length;
      if (size > MAX_BODY) {
        reject(new Error("body too large"));
        req.destroy();
        return;
      }
      chunks.push(c);
    });
    req.on("end", () => resolve(Buffer.concat(chunks).toString("utf8")));
    req.on("error", reject);
  });
}

function send(res: ServerResponse, code: number, body: unknown): void {
  const text = typeof body === "string" ? body : JSON.stringify(body);
  res.writeHead(code, { "content-type": "application/json" });
  res.end(text);
}

export function createApp(): { server: ReturnType<typeof createServer>; graph: CoreGraph } {
  const env = loadEnv();
  const db = openDb(env.dbPath);
  const graph = buildGraph({ db });
  const spec = loadSpec();

  const server = createServer((req, res) => {
    void (async () => {
      const url = new URL(req.url ?? "/", "http://localhost");
      const method = req.method ?? "GET";
      const path = url.pathname;

      if (method === "GET" && path === "/healthz") return send(res, 200, { status: "ok" });
      if (method === "GET" && path === "/info") {
        return send(res, 200, {
          id: env.deploymentId,
          template: env.template,
          templateVersion: env.templateVersion,
        });
      }
      if (method === "GET" && path === "/openapi.json") {
        res.writeHead(200, { "content-type": "application/json" });
        return res.end(spec);
      }

      if (method === "POST" && path === "/sessions") {
        const id = randomUUID();
        ensureSession(db, id);
        return send(res, 200, { id });
      }

      const turnMatch = path.match(/^\/sessions\/([^/]+)\/turns$/);
      if (method === "POST" && turnMatch) {
        const id = turnMatch[1]!;
        if (!sessionExists(db, id)) return send(res, 404, { error: "unknown session" });
        let parsed: unknown;
        try {
          parsed = JSON.parse(await readBody(req));
        } catch {
          return send(res, 400, { error: "invalid JSON body" });
        }
        const delta = (parsed as { delta?: unknown }).delta;
        if (typeof delta !== "number" || !Number.isFinite(delta)) {
          return send(res, 400, { error: "delta must be a finite number" });
        }
        try {
          const config = { configurable: { thread_id: id } };
          const step: GraphStep = { delta };
          const stream = await graph.stream(step, config);
          for await (const chunk of stream) {
            void chunk;
          }
          const state = await graph.getState(config);
          const count = (state.values as { count?: unknown }).count;
          if (typeof count !== "number") throw new Error("counter state missing count");
          return send(res, 200, { count });
        } catch (err) {
          log("warn", "turn failed", { error: String(err) });
          return send(res, 502, { error: "turn failed" });
        }
      }

      const stateMatch = path.match(/^\/sessions\/([^/]+)\/state$/);
      if (method === "GET" && stateMatch) {
        const id = stateMatch[1]!;
        if (!sessionExists(db, id)) return send(res, 404, { error: "unknown session" });
        try {
          const state = await graph.getState({ configurable: { thread_id: id } });
          const count = (state.values as { count?: unknown } | undefined)?.count;
          if (typeof count !== "number") return send(res, 200, {});
          return send(res, 200, { count });
        } catch (err) {
          log("warn", "state read failed", { error: String(err) });
          return send(res, 502, { error: "state read failed" });
        }
      }

      return send(res, 404, { error: "not found" });
    })().catch((err: unknown) => {
      log("warn", "request failed", { error: String(err) });
      if (!res.headersSent) send(res, 500, { error: "internal error" });
      else res.end();
    });
  });

  return { server, graph };
}

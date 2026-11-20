// Template e2e: counter steps plus state projection via graph checkpoints.
// Runs against the dev route (E2E_BASE_URL/<path>) fully offline: the
// counter capability needs no model and no network.

import { describe, it, before } from "node:test";
import assert from "node:assert/strict";

function baseURL(): string {
  const found = Object.entries(process.env).filter(([k]) => k.startsWith("E2E_APP_")).map(([, v]) => (v ?? "").replace(/\/$/, ""));
  if (found.length === 1 && found[0]) return found[0] as string;
  const base = (process.env["E2E_BASE_URL"] ?? "").replace(/\/$/, "");
  assert.ok(base, "set E2E_BASE_URL or exactly one E2E_APP_<ID> variable");
  assert.ok(found.length <= 1, "multiple E2E_APP_* variables set; test one deployment per run");
  return base;
}

const BASE = baseURL();

async function api(method: string, path: string, body?: unknown): Promise<{ code: number; json: unknown }> {
  const res = await fetch(`${BASE}${path}`, {
    method,
    headers: {"content-type": "application/json"},
    body: body === undefined ? undefined : JSON.stringify(body),
  });
  const json = (await res.json()) as unknown;
  return {code: res.status, json};
}

function field<T>(obj: unknown, name: string): T {
  assert.ok(typeof obj === "object" && obj !== null, "response is an object");
  assert.ok(name in obj, `response has ${name}`);
  return (obj as Record<string, unknown>)[name] as T;
}

async function openSession(): Promise<string> {
  const opened = await api("POST", "/sessions");
  assert.equal(opened.code, 200);
  const session = field<string>(opened.json, "id");
  assert.ok(session.length > 0);
  return session;
}

describe("langchain api", () => {
  before(() => {
    assert.ok(BASE, "base URL resolves");
  });

  it("serves the platform contract", async () => {
    const health = await api("GET", "/healthz");
    assert.equal(health.code, 200);
    assert.deepEqual(health.json, {status: "ok"});

    const info = await api("GET", "/info");
    assert.equal(info.code, 200);
    assert.match(field<string>(info.json, "id"), /^[a-z0-9-]+_[a-z0-9-]+_[a-z0-9-]+$/);
    assert.equal(field<string>(info.json, "template"), "langchain-api");
    assert.match(field<string>(info.json, "templateVersion"), /^\d+\.\d+$/);

    const spec = await api("GET", "/openapi.json");
    assert.equal(spec.code, 200);
    const paths = field<Record<string, unknown>>(spec.json, "paths");
    assert.ok("/sessions" in paths);
    assert.ok("/sessions/{id}/turns" in paths);
    assert.ok("/sessions/{id}/state" in paths);
    assert.ok(!("/sessions/{id}/messages" in paths));
  });

  it("opens a session with empty state", async () => {
    const session = await openSession();
    const state = await api("GET", `/sessions/${session}/state`);
    assert.equal(state.code, 200);
    assert.deepEqual(state.json, {});
  });

  it("accumulates counter steps and projects state", async () => {
    const session = await openSession();

    const first = await api("POST", `/sessions/${session}/turns`, {delta: 2});
    assert.equal(first.code, 200);
    assert.equal(field<number>(first.json, "count"), 2);

    const second = await api("POST", `/sessions/${session}/turns`, {delta: 3});
    assert.equal(second.code, 200);
    assert.equal(field<number>(second.json, "count"), 5);

    const state = await api("GET", `/sessions/${session}/state`);
    assert.equal(state.code, 200);
    assert.equal(field<number>(state.json, "count"), 5);
  });

  it("rejects unknown sessions and bad bodies", async () => {
    const missingTurn = await api("POST", "/sessions/nope/turns", {delta: 1});
    assert.equal(missingTurn.code, 404);
    const missingState = await api("GET", "/sessions/nope/state");
    assert.equal(missingState.code, 404);
    const session = await openSession();
    const missingDelta = await api("POST", `/sessions/${session}/turns`, {});
    assert.equal(missingDelta.code, 400);
    const stringDelta = await api("POST", `/sessions/${session}/turns`, {delta: "two"});
    assert.equal(stringDelta.code, 400);
  });
});

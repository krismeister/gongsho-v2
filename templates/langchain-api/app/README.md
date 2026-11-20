# Deployment README — {{ID}}

LangGraph counter foundation (`langchain-api` template). In-process
single-node graph with a SQLite-backed checkpointer; sessions are thread
primitives, and state projects the running count as JSON. The counter is
the example capability: it shows where to add channels, nodes, and
routes as the app grows.

## Direct fallback (no harness)

```sh
cp .example.env .env   # then set DB_PATH/SOCKET_PATH/DEPLOYMENT_ID/TEMPLATE/TEMPLATE_VERSION
sh <repo>/tools/pnpm install
sh <repo>/tools/pnpm exec tsc -b
node dist/main.js      # serves $SOCKET_PATH
```

With no `LLM_API_KEY` the deterministic stub answers `invokeModel`
calls (offline default); the counter capability itself needs no model.
`src/model.ts` is prompt-in/text-out for future nodes — no route calls
it. Set `LLM_BASE_URL`/`LLM_API_KEY`/`LLM_MODEL` when a node needs a
real model (OpenAI-compatible chat completions).

## Flow

```sh
curl --unix-socket "$SOCKET_PATH" -X POST http://localhost/sessions
curl --unix-socket "$SOCKET_PATH" -X POST http://localhost/sessions/<id>/turns \
  -d '{"delta":2}'
curl --unix-socket "$SOCKET_PATH" http://localhost/sessions/<id>/state
```

Each turn adds the delta to the session count and returns `{count}`;
`GET .../state` projects the checkpointed count (`{}` before the first
turn).

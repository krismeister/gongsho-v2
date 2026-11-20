// Counter graph: one core node adding the step delta to the running
// count. Threads are sessions (thread_id == session id); the SQLite
// saver makes the count durable across restarts. Capabilities grow by
// adding channels here plus nodes in buildGraph and routes in server.ts.

import type { DatabaseSync } from "node:sqlite";
import { Annotation, END, START, StateGraph } from "@langchain/langgraph";
import { SqliteSaver } from "./saver.js";

const CoreAnnotation = Annotation.Root({
  count: Annotation<number>({ reducer: (left, right) => left + right, default: () => 0 }),
  delta: Annotation<number>,
});

export interface GraphStep {
  delta: number;
}

export interface GraphDeps {
  db: DatabaseSync;
}

export function buildGraph(deps: GraphDeps) {
  const { db } = deps;

  async function core(state: typeof CoreAnnotation.State) {
    return { count: state.delta };
  }

  const graph = new StateGraph(CoreAnnotation)
    .addNode("core", core)
    .addEdge(START, "core")
    .addEdge("core", END)
    .compile({ checkpointer: new SqliteSaver(db) });

  return graph;
}

export type CoreGraph = ReturnType<typeof buildGraph>;

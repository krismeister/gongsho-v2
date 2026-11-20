// Model calls behind one function: prompt text in, reply text out. With
// no LLM_API_KEY the deterministic offline stub answers, so the template
// scaffolds, builds, and typechecks with no key and no network. Not wired
// to any route: the counter capability runs fully offline. Apps call
// invokeModel from their own nodes as they grow.

export interface ModelConfig {
  baseUrl: string;
  apiKey: string;
  model: string;
}

function stubText(prompt: string): string {
  return `STUB: ${prompt}`;
}

export async function invokeModel(prompt: string, cfg: ModelConfig): Promise<string> {
  if (!cfg.apiKey) return stubText(prompt);
  const res = await fetch(`${cfg.baseUrl.replace(/\/$/, "")}/chat/completions`, {
    method: "POST",
    headers: { "content-type": "application/json", authorization: `Bearer ${cfg.apiKey}` },
    body: JSON.stringify({ model: cfg.model, messages: [{ role: "user", content: prompt }], temperature: 0 }),
    signal: AbortSignal.timeout(60_000),
  });
  if (!res.ok) throw new Error(`model request failed with status ${res.status}`);
  const data = (await res.json()) as {
    choices?: Array<{ message?: { content?: string } }>;
  };
  const text = data.choices?.[0]?.message?.content?.trim();
  if (!text) throw new Error("model returned no content");
  return text;
}

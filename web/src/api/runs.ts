import type { RunView, StepSpec } from "./types";

export class ApiError extends Error {}

async function errorOf(res: Response): Promise<ApiError> {
  try {
    const body = (await res.json()) as { error?: { code?: string; message?: string } };
    if (body.error?.message) {
      return new ApiError(`${body.error.message}（${res.status}）`);
    }
  } catch {
    // JSON でなければ状態だけ伝える
  }
  return new ApiError(`Server がエラーを返した（${res.status}）`);
}

export async function request(url: string, init?: RequestInit): Promise<Response> {
  let res: Response;
  try {
    res = await fetch(url, init);
  } catch {
    throw new ApiError("Server につながらない");
  }
  if (!res.ok) throw await errorOf(res);
  return res;
}

export async function startRun(terminalId: string, steps: StepSpec[]): Promise<string> {
  const res = await request("/api/runs", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ terminal_id: terminalId, steps }),
  });
  const body = (await res.json()) as { run_id: string };
  return body.run_id;
}

export async function getRun(runId: string): Promise<RunView> {
  const res = await request(`/api/runs/${encodeURIComponent(runId)}`);
  return (await res.json()) as RunView;
}

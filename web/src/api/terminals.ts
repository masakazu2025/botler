import { request } from "./runs";
import type { CreateTerminalRequest, TerminalDetail, TerminalView, UpdateTerminalRequest } from "./types";

const JSON_HEADERS = { "Content-Type": "application/json" };

export async function listTerminals(): Promise<TerminalView[]> {
  const res = await request("/api/terminals");
  const body = (await res.json()) as { terminals: TerminalView[] };
  return body.terminals;
}

export async function getTerminal(id: string): Promise<TerminalDetail> {
  const res = await request(`/api/terminals/${encodeURIComponent(id)}`);
  return (await res.json()) as TerminalDetail;
}

export async function createTerminal(req: CreateTerminalRequest): Promise<TerminalView> {
  const res = await request("/api/terminals", { method: "POST", headers: JSON_HEADERS, body: JSON.stringify(req) });
  return (await res.json()) as TerminalView;
}

export async function updateTerminal(id: string, req: UpdateTerminalRequest): Promise<TerminalView> {
  const res = await request(`/api/terminals/${encodeURIComponent(id)}`, {
    method: "PUT",
    headers: JSON_HEADERS,
    body: JSON.stringify(req),
  });
  return (await res.json()) as TerminalView;
}

export async function deleteTerminal(id: string): Promise<void> {
  await request(`/api/terminals/${encodeURIComponent(id)}`, { method: "DELETE" });
}

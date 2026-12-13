import type { StepArguments, StepSpec, ToolName } from "../api/types";

export const TOOLS: ToolName[] = ["click", "press_key", "focus_window", "wait"];

export interface FieldDef {
  name: string;
  label: string;
  numeric: boolean;
}

export const FIELDS: Record<ToolName, FieldDef[]> = {
  click: [
    { name: "x", label: "x", numeric: true },
    { name: "y", label: "y", numeric: true },
  ],
  press_key: [{ name: "key", label: "キー", numeric: false }],
  focus_window: [{ name: "title", label: "タイトル", numeric: false }],
  wait: [{ name: "ms", label: "ミリ秒", numeric: true }],
};

export interface StepDraft {
  id: number;
  tool: ToolName;
  values: Record<string, string>;
}

let nextId = 1;

export function newDraft(tool: ToolName = "click"): StepDraft {
  return { id: nextId++, tool, values: {} };
}

export function toSpec(d: StepDraft): StepSpec {
  const args: StepArguments = {};
  for (const f of FIELDS[d.tool]) {
    const v = d.values[f.name] ?? "";
    args[f.name] = f.numeric ? (v.trim() === "" ? 0 : Number(v)) : v;
  }
  return { tool: d.tool, arguments: args };
}

export type ParseResult = { ok: true; steps: StepDraft[] } | { ok: false; message: string };

function isRecord(v: unknown): v is Record<string, unknown> {
  return typeof v === "object" && v !== null && !Array.isArray(v);
}

// シナリオの JSON（STEP の配列、または {"steps": [...]}）を StepDraft に直す。悪いところは番号つきで返す。
export function parseScenario(text: string): ParseResult {
  let data: unknown;
  try {
    data = JSON.parse(text);
  } catch {
    return { ok: false, message: "JSON として読めません" };
  }
  const list = isRecord(data) && "steps" in data ? data.steps : data;
  if (!Array.isArray(list)) {
    return { ok: false, message: "STEP の配列（または {\"steps\": [...]}）ではありません" };
  }
  const steps: StepDraft[] = [];
  for (let i = 0; i < list.length; i++) {
    const item: unknown = list[i];
    const at = `${i + 1} 番目の STEP`;
    if (!isRecord(item)) return { ok: false, message: `${at}：オブジェクトではありません` };
    const tool = item.tool;
    if (typeof tool !== "string" || !(TOOLS as string[]).includes(tool)) {
      return { ok: false, message: `${at}：tool が知らないものです（${String(tool)}）` };
    }
    const args = item.arguments;
    if (!isRecord(args)) return { ok: false, message: `${at}：arguments がオブジェクトではありません` };
    const values: Record<string, string> = {};
    for (const f of FIELDS[tool as ToolName]) {
      const v = args[f.name];
      if (v === undefined) return { ok: false, message: `${at}：${f.name} がありません` };
      if (f.numeric) {
        if (typeof v !== "number" || !Number.isFinite(v)) {
          return { ok: false, message: `${at}：${f.name} が数でない` };
        }
        values[f.name] = String(v);
      } else {
        if (typeof v !== "string") return { ok: false, message: `${at}：${f.name} が文字列でない` };
        values[f.name] = v;
      }
    }
    steps.push({ id: nextId++, tool: tool as ToolName, values });
  }
  return { ok: true, steps };
}

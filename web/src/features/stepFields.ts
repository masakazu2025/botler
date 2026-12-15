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
  // key か name のどちらか一方（fieldsOf で選ぶ）
  press_key: [
    { name: "key", label: "キー", numeric: false },
    { name: "name", label: "キー名", numeric: false },
    // name のときだけ。省略できる
    { name: "screen", label: "画面", numeric: false },
  ],
  focus_window: [{ name: "title", label: "タイトル", numeric: false }],
  wait: [{ name: "ms", label: "ミリ秒", numeric: true }],
};

export type PressKeyBy = "key" | "name";

export function pressKeyBy(d: StepDraft): PressKeyBy {
  return d.values.name !== undefined ? "name" : "key";
}

// STEP が入れる項目。press_key は key か name のどちらか一方。
export function fieldsOf(d: StepDraft): FieldDef[] {
  if (d.tool !== "press_key") return FIELDS[d.tool];
  const by = pressKeyBy(d);
  return FIELDS.press_key.filter((f) => f.name === by || (by === "name" && f.name === "screen"));
}

// 空でも STEP に入れてよい項目
export function isOptional(f: FieldDef): boolean {
  return f.name === "screen";
}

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
  for (const f of fieldsOf(d)) {
    const v = d.values[f.name] ?? "";
    if (isOptional(f) && v === "") continue;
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
    let fields = FIELDS[tool as ToolName];
    if (tool === "press_key") {
      const hasKey = args.key !== undefined;
      const hasName = args.name !== undefined;
      if (hasKey === hasName) return { ok: false, message: `${at}：key か name のどちらか一方が要ります` };
      fields = fields.filter((f) => f.name === (hasName ? "name" : "key") || (hasName && f.name === "screen"));
      if (hasKey && args.screen !== undefined) return { ok: false, message: `${at}：screen は name と一緒にだけ使えます` };
    }
    for (const f of fields) {
      const v = args[f.name];
      if (v === undefined && isOptional(f)) continue;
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

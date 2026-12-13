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

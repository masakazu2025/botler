// Server（server/botler_server/models.py）の dataclass とそろえる。
export type ToolName = "click" | "press_key" | "focus_window" | "wait";

export type StepArguments = Record<string, string | number>;

export interface StepSpec {
  tool: ToolName;
  arguments: StepArguments;
}

export type StepState = "pending" | "running" | "succeeded" | "failed" | "skipped";
export type RunState = "running" | "succeeded" | "failed";

export interface StepView {
  index: number;
  tool: ToolName;
  arguments: StepArguments;
  state: StepState;
  text: string;
  error: string | null;
}

export interface RunView {
  run_id: string;
  state: RunState;
  steps: StepView[];
}

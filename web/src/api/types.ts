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
  terminal_id: string;
  steps: StepView[];
}

export interface TerminalView {
  terminal_id: string;
  name: string;
  agent_url: string;
  app_settings_dir: string;
}

export interface KeymapEntry {
  name: string;
  key: string | null;
  conflict: boolean;
}

export interface ScreenKeymapEntry {
  screen: string;
  name: string;
  key: string | null;
}

// GET /api/terminals/<id> だけが返す
export interface TerminalDetail extends TerminalView {
  keymap: KeymapEntry[];
  screen_keymap: ScreenKeymapEntry[];
  keymap_error: string | null;
}

export interface CreateTerminalRequest {
  name: string;
  agent_url: string;
  token: string;
  app_settings_dir?: string;
}

// 渡した項目だけ変える
export type UpdateTerminalRequest = Partial<CreateTerminalRequest>;

import type { RunView, RunState, StepState } from "../api/types";
import { DataTable, StatusBadge, type Tone } from "../ui";

const STEP_LABEL: Record<StepState, string> = {
  pending: "待ち",
  running: "実行中",
  succeeded: "成功",
  failed: "失敗",
  skipped: "飛ばした",
};
const STEP_TONE: Record<StepState, Tone> = {
  pending: "secondary",
  running: "primary",
  succeeded: "success",
  failed: "danger",
  skipped: "warning",
};
const RUN_LABEL: Record<RunState, string> = { running: "実行中", succeeded: "成功", failed: "失敗" };
const RUN_TONE: Record<RunState, Tone> = { running: "primary", succeeded: "success", failed: "danger" };

export function RunResult({ run, terminalName }: { run: RunView; terminalName?: string }) {
  const failed = run.steps.find((s) => s.state === "failed");
  return (
    <div>
      <p>
        端末：{terminalName ?? run.terminal_id}
        <span className="ms-3" />
        全体の状態：<StatusBadge label={RUN_LABEL[run.state]} tone={RUN_TONE[run.state]} />
        {failed && (
          <span className="ms-3 text-danger">
            STEP {failed.index} で失敗：{failed.error ?? "理由なし"}
          </span>
        )}
      </p>
      <DataTable>
        <thead>
          <tr>
            <th>番号</th>
            <th>tool</th>
            <th>引数</th>
            <th>状態</th>
            <th>text</th>
            <th>error</th>
          </tr>
        </thead>
        <tbody>
          {run.steps.map((s) => (
            <tr key={s.index} className={s.state === "failed" ? "table-danger" : undefined}>
              <td>{s.index}</td>
              <td>{s.tool}</td>
              <td>{JSON.stringify(s.arguments)}</td>
              <td>
                <StatusBadge label={STEP_LABEL[s.state]} tone={STEP_TONE[s.state]} />
              </td>
              <td>{s.text}</td>
              <td>{s.error ?? ""}</td>
            </tr>
          ))}
        </tbody>
      </DataTable>
    </div>
  );
}

import { useEffect, useRef, useState } from "react";
import { getRun, startRun } from "../api/runs";
import { listTerminals } from "../api/terminals";
import type { RunView, TerminalView } from "../api/types";
import { ActionButton, ChoiceSelect, ErrorNotice, FileInput, TextLink, WarningNotice } from "../ui";
import { RunResult } from "./RunResult";
import { StepEditor } from "./StepEditor";
import { newDraft, parseScenario, toSpec, type StepDraft } from "./stepFields";

const POLL_MS = 500;

export function RunScenario() {
  const [steps, setSteps] = useState<StepDraft[]>(() => [newDraft()]);
  const [run, setRun] = useState<RunView | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);
  const [loadError, setLoadError] = useState<string | null>(null);
  const [terminals, setTerminals] = useState<TerminalView[] | null>(null);
  const [selectedId, setSelectedId] = useState("");
  const alive = useRef(true);

  useEffect(() => {
    alive.current = true;
    listTerminals().then(
      (list) => {
        if (alive.current) setTerminals(list);
      },
      (e) => {
        if (!alive.current) return;
        setTerminals([]);
        setError(e instanceof Error ? e.message : "不明なエラー");
      },
    );
    return () => {
      alive.current = false;
    };
  }, []);

  const terminalId = terminals?.find((t) => t.terminal_id === selectedId)?.terminal_id ?? terminals?.[0]?.terminal_id ?? "";
  const noTerminal = terminals !== null && terminals.length === 0;

  const sleep = (ms: number) => new Promise((r) => setTimeout(r, ms));

  const load = async (file: File) => {
    const result = parseScenario(await file.text());
    if (!alive.current) return;
    if (result.ok) {
      setSteps(result.steps);
      setLoadError(null);
    } else {
      setLoadError(`${file.name}：${result.message}`);
    }
  };

  const start = async () => {
    setBusy(true);
    setError(null);
    setRun(null);
    try {
      const runId = await startRun(terminalId, steps.map(toSpec));
      for (;;) {
        const view = await getRun(runId);
        if (!alive.current) return;
        setRun(view);
        if (view.state !== "running") break;
        await sleep(POLL_MS);
        if (!alive.current) return;
      }
    } catch (e) {
      if (alive.current) setError(e instanceof Error ? e.message : "不明なエラー");
    } finally {
      if (alive.current) setBusy(false);
    }
  };

  return (
    <div>
      <div className="mb-3">
        <FileInput label="シナリオの JSON を読み込む" accept=".json,application/json" disabled={busy} onFile={load} />
      </div>
      {loadError && <ErrorNotice message={loadError} />}
      <StepEditor steps={steps} onChange={setSteps} disabled={busy} />
      {noTerminal && (
        <WarningNotice>
          端末がないので流せない。<TextLink to="/terminals" label="端末の画面" />で登録する。
        </WarningNotice>
      )}
      <div className="mb-3 d-flex gap-2 align-items-center">
        {terminals && terminals.length > 0 && (
          <ChoiceSelect
            label="流す端末"
            value={terminalId}
            disabled={busy}
            options={terminals.map((t) => ({ value: t.terminal_id, label: t.name }))}
            onChange={setSelectedId}
          />
        )}
        <ActionButton label="流す" disabled={busy || steps.length === 0 || terminalId === ""} onClick={start} />
      </div>
      {error && <ErrorNotice message={error} />}
      {run && <RunResult run={run} terminalName={terminals?.find((t) => t.terminal_id === run.terminal_id)?.name} />}
    </div>
  );
}

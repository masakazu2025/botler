import { useEffect, useRef, useState } from "react";
import { getRun, startRun } from "../api/runs";
import type { RunView } from "../api/types";
import { ActionButton, ErrorNotice, FileInput } from "../ui";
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
  const alive = useRef(true);

  useEffect(() => {
    alive.current = true;
    return () => {
      alive.current = false;
    };
  }, []);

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
      const runId = await startRun(steps.map(toSpec));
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
      <div className="mb-3">
        <ActionButton label="流す" disabled={busy || steps.length === 0} onClick={start} />
      </div>
      {error && <ErrorNotice message={error} />}
      {run && <RunResult run={run} />}
    </div>
  );
}

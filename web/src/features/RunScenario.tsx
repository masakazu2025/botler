import { useEffect, useRef, useState } from "react";
import { getRun, startRun } from "../api/runs";
import type { RunView } from "../api/types";
import { ActionButton, ErrorNotice } from "../ui";
import { RunResult } from "./RunResult";
import { StepEditor } from "./StepEditor";
import { newDraft, toSpec, type StepDraft } from "./stepFields";

const POLL_MS = 500;

export function RunScenario() {
  const [steps, setSteps] = useState<StepDraft[]>(() => [newDraft()]);
  const [run, setRun] = useState<RunView | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);
  const alive = useRef(true);

  useEffect(() => {
    alive.current = true;
    return () => {
      alive.current = false;
    };
  }, []);

  const sleep = (ms: number) => new Promise((r) => setTimeout(r, ms));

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
      <StepEditor steps={steps} onChange={setSteps} disabled={busy} />
      <div className="mb-3">
        <ActionButton label="流す" disabled={busy || steps.length === 0} onClick={start} />
      </div>
      {error && <ErrorNotice message={error} />}
      {run && <RunResult run={run} />}
    </div>
  );
}

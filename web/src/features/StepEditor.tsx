import { ActionButton, SelectInput, TextInput } from "../ui";
import type { ToolName } from "../api/types";
import { TOOLS, fieldsOf, newDraft, pressKeyBy, type PressKeyBy, type StepDraft } from "./stepFields";

interface Props {
  steps: StepDraft[];
  onChange: (steps: StepDraft[]) => void;
  disabled: boolean;
}

export function StepEditor({ steps, onChange, disabled }: Props) {
  const update = (i: number, d: StepDraft) => onChange(steps.map((s, j) => (j === i ? d : s)));
  const move = (i: number, to: number) => {
    const next = [...steps];
    const [item] = next.splice(i, 1);
    next.splice(to, 0, item);
    onChange(next);
  };

  return (
    <div className="mb-3">
      {steps.length === 0 && <p className="text-muted">STEP がありません。足してください。</p>}
      {steps.map((s, i) => (
        <div className="d-flex gap-2 align-items-center mb-2" key={s.id} role="group" aria-label={`STEP ${i + 1}`}>
          <span style={{ width: "2rem" }}>{i + 1}</span>
          <div style={{ width: "10rem" }}>
            <SelectInput
              label={`STEP ${i + 1} の tool`}
              value={s.tool}
              options={TOOLS}
              onChange={(v) => update(i, { ...s, tool: v as ToolName, values: {} })}
            />
          </div>
          {s.tool === "press_key" && (
            <div style={{ width: "6rem" }}>
              <SelectInput
                label={`STEP ${i + 1} の指定`}
                value={pressKeyBy(s)}
                options={["key", "name"]}
                onChange={(v) => update(i, { ...s, values: (v as PressKeyBy) === "name" ? { name: "" } : {} })}
              />
            </div>
          )}
          {fieldsOf(s).map((f) => (
            <div key={f.name} style={{ width: "10rem" }}>
              <TextInput
                label={`STEP ${i + 1} の ${f.label}`}
                value={s.values[f.name] ?? ""}
                onChange={(v) => update(i, { ...s, values: { ...s.values, [f.name]: v } })}
              />
            </div>
          ))}
          <ActionButton label="上へ" small variant="secondary" disabled={disabled || i === 0} onClick={() => move(i, i - 1)} />
          <ActionButton
            label="下へ"
            small
            variant="secondary"
            disabled={disabled || i === steps.length - 1}
            onClick={() => move(i, i + 1)}
          />
          <ActionButton
            label="消す"
            small
            variant="danger"
            disabled={disabled}
            onClick={() => onChange(steps.filter((_, j) => j !== i))}
          />
        </div>
      ))}
      <ActionButton label="STEP を足す" variant="secondary" disabled={disabled} onClick={() => onChange([...steps, newDraft()])} />
    </div>
  );
}

import { useState } from "react";
import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it } from "vitest";
import { StepEditor } from "./StepEditor";
import { newDraft, toSpec, type StepDraft } from "./stepFields";

let latest: StepDraft[] = [];

function Harness({ initial }: { initial: StepDraft[] }) {
  const [steps, setSteps] = useState(initial);
  return (
    <StepEditor
      steps={steps}
      onChange={(next) => {
        latest = next;
        setSteps(next);
      }}
      disabled={false}
    />
  );
}

describe("StepEditor の画面", () => {
  it("name 指定のときだけ画面を出し、入れた値が screen になる。key に切り替えると消える", async () => {
    const user = userEvent.setup();
    render(<Harness initial={[newDraft("press_key")]} />);
    expect(screen.queryByLabelText("STEP 1 の 画面")).toBeNull();
    await user.selectOptions(screen.getByLabelText("STEP 1 の指定"), "name");
    await user.type(screen.getByLabelText("STEP 1 の キー名"), "新規");
    expect(toSpec(latest[0]).arguments).toEqual({ name: "新規" });
    await user.type(screen.getByLabelText("STEP 1 の 画面"), "list");
    expect(toSpec(latest[0]).arguments).toEqual({ name: "新規", screen: "list" });
    await user.selectOptions(screen.getByLabelText("STEP 1 の指定"), "key");
    expect(screen.queryByLabelText("STEP 1 の 画面")).toBeNull();
    expect(toSpec(latest[0]).arguments).toEqual({ key: "" });
  });

  it("読み込んだ screen が入力に戻る", () => {
    render(<Harness initial={[{ ...newDraft("press_key"), values: { name: "新規", screen: "list" } }]} />);
    expect(screen.getByLabelText("STEP 1 の 画面")).toHaveValue("list");
  });
});

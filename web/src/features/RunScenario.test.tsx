import { render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { MemoryRouter } from "react-router-dom";
import { afterEach, beforeEach, vi } from "vitest";
import { RunScenario } from "./RunScenario";

function json(body: unknown, status = 200): Response {
  return new Response(JSON.stringify(body), { status, headers: { "Content-Type": "application/json" } });
}

function runView(state: string, steps: Array<Record<string, unknown>>) {
  return { run_id: "r1", state, terminal_id: "t2", steps };
}

const TERMINALS = { terminals: [{ terminal_id: "t1", name: "検証機", agent_url: "http://a" }, { terminal_id: "t2", name: "予備機", agent_url: "http://b" }] };

function renderRun() {
  return render(
    <MemoryRouter>
      <RunScenario />
    </MemoryRouter>,
  );
}

beforeEach(() => {
  vi.stubGlobal("fetch", vi.fn().mockResolvedValue(json(TERMINALS)));
});
afterEach(() => {
  vi.unstubAllGlobals();
});

const step = (over: Record<string, unknown>) => ({
  index: 1,
  tool: "click",
  arguments: { x: 0, y: 0 },
  state: "pending",
  text: "",
  error: null,
  ...over,
});

describe("STEP の編集", () => {
  it("足す・動かす・消す", async () => {
    const user = userEvent.setup();
    renderRun();
    await user.click(screen.getByRole("button", { name: "STEP を足す" }));
    expect(screen.getAllByRole("group")).toHaveLength(2);

    await user.selectOptions(screen.getByLabelText("STEP 2 の tool"), "wait");
    await user.type(screen.getByLabelText("STEP 2 の ミリ秒"), "100");
    const second = screen.getByRole("group", { name: "STEP 2" });
    await user.click(within(second).getByRole("button", { name: "上へ" }));
    expect(screen.getByLabelText("STEP 1 の tool")).toHaveValue("wait");

    await user.click(within(screen.getByRole("group", { name: "STEP 1" })).getByRole("button", { name: "消す" }));
    expect(screen.getAllByRole("group")).toHaveLength(1);
    expect(screen.getByLabelText("STEP 1 の tool")).toHaveValue("click");
  });
});

describe("JSON の読み込み", () => {
  const file = (text: string) => new File([text], "s.json", { type: "application/json" });

  it("読み込んだ STEP が入る", async () => {
    const user = userEvent.setup();
    renderRun();
    await user.upload(
      screen.getByLabelText("シナリオの JSON を読み込む"),
      file(JSON.stringify({ steps: [{ tool: "wait", arguments: { ms: 30 } }, { tool: "click", arguments: { x: 4, y: 5 } }] })),
    );
    expect(await screen.findByLabelText("STEP 2 の x")).toHaveValue("4");
    expect(screen.getByLabelText("STEP 1 の tool")).toHaveValue("wait");
    expect(screen.getByLabelText("STEP 1 の ミリ秒")).toHaveValue("30");
  });

  it("悪いファイルは理由を出し、今の STEP を変えない", async () => {
    const user = userEvent.setup();
    renderRun();
    await user.type(screen.getByLabelText("STEP 1 の x"), "9");
    await user.upload(
      screen.getByLabelText("シナリオの JSON を読み込む"),
      file(JSON.stringify([{ tool: "click", arguments: { x: 1, y: 2 } }, { tool: "click", arguments: { x: "a", y: 2 } }])),
    );
    expect(await screen.findByText(/2 番目の STEP：x が数でない/)).toBeInTheDocument();
    expect(screen.getByLabelText("STEP 1 の x")).toHaveValue("9");
    expect(screen.getAllByRole("group")).toHaveLength(1);
  });
});

describe("流す", () => {
  const f = () => vi.mocked(fetch);

  it("送って、取りに行き、終わりで止まる", async () => {
    const user = userEvent.setup();
    f().mockResolvedValueOnce(json(TERMINALS))
      .mockResolvedValueOnce(json({ run_id: "r1" }, 202))
      .mockResolvedValueOnce(json(runView("running", [step({ state: "running" })])))
      .mockResolvedValueOnce(json(runView("failed", [step({ state: "failed", error: "窓がない" }), step({ index: 2, state: "skipped" })])));
    renderRun();
    await user.type(screen.getByLabelText("STEP 1 の x"), "5");
    await user.selectOptions(await screen.findByLabelText("流す端末"), "予備機");
    await user.click(screen.getByRole("button", { name: "流す" }));
    expect(screen.getByRole("button", { name: "流す" })).toBeDisabled();

    await screen.findByText(/STEP 1 で失敗：窓がない/, undefined, { timeout: 3000 });
    await waitFor(() => expect(screen.getByRole("button", { name: "流す" })).toBeEnabled());
    expect(screen.getByText("飛ばした")).toBeInTheDocument();
    expect(f()).toHaveBeenCalledTimes(4);
    const [url, init] = f().mock.calls[1];
    expect(url).toBe("/api/runs");
    expect(JSON.parse(String((init as RequestInit).body))).toEqual({
      terminal_id: "t2",
      steps: [{ tool: "click", arguments: { x: 5, y: 0 } }],
    });
    await new Promise((r) => setTimeout(r, 700));
    expect(f()).toHaveBeenCalledTimes(4);
  });

  it("400 を画面に出す", async () => {
    const user = userEvent.setup();
    f().mockResolvedValueOnce(json(TERMINALS)).mockResolvedValueOnce(json({ error: { code: "invalid_request", message: "x が足りない" } }, 400));
    renderRun();
    await screen.findByLabelText("流す端末");
    await user.click(screen.getByRole("button", { name: "流す" }));
    expect(await screen.findByText(/x が足りない（400）/)).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "流す" })).toBeEnabled();
  });

  it("つながらないときを画面に出す", async () => {
    const user = userEvent.setup();
    f().mockResolvedValueOnce(json(TERMINALS)).mockRejectedValueOnce(new TypeError("fail"));
    renderRun();
    await screen.findByLabelText("流す端末");
    await user.click(screen.getByRole("button", { name: "流す" }));
    expect(await screen.findByText("Server につながらない")).toBeInTheDocument();
  });

  it("404 を画面に出す", async () => {
    const user = userEvent.setup();
    f()
      .mockResolvedValueOnce(json(TERMINALS))
      .mockResolvedValueOnce(json({ run_id: "r1" }, 202))
      .mockResolvedValueOnce(json({ error: { code: "not_found", message: "run がない" } }, 404));
    renderRun();
    await screen.findByLabelText("流す端末");
    await user.click(screen.getByRole("button", { name: "流す" }));
    expect(await screen.findByText(/run がない（404）/)).toBeInTheDocument();
  });

  it("端末がないと流せず、端末の画面へのリンクを出す", async () => {
    f().mockResolvedValueOnce(json({ terminals: [] }));
    renderRun();
    expect(await screen.findByText(/端末がないので流せない/)).toBeInTheDocument();
    expect(screen.getByRole("link", { name: "端末の画面" })).toHaveAttribute("href", "/terminals");
    expect(screen.getByRole("button", { name: "流す" })).toBeDisabled();
  });

  it("結果に端末名を出す", async () => {
    const user = userEvent.setup();
    f().mockResolvedValueOnce(json(TERMINALS))
      .mockResolvedValueOnce(json({ run_id: "r1" }, 202))
      .mockResolvedValueOnce(json(runView("succeeded", [step({ state: "succeeded" })])));
    renderRun();
    await screen.findByLabelText("流す端末");
    await user.click(screen.getByRole("button", { name: "流す" }));
    expect(await screen.findByText(/端末：予備機/)).toBeInTheDocument();
    expect(JSON.parse(String((f().mock.calls[1][1] as RequestInit).body)).terminal_id).toBe("t1");
  });
});

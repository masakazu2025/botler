import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, beforeEach, vi } from "vitest";
import { Terminals } from "./Terminals";

function json(body: unknown, status = 200): Response {
  return new Response(JSON.stringify(body), { status, headers: { "Content-Type": "application/json" } });
}
const T1 = { terminal_id: "t1", name: "検証機", agent_url: "http://a" };

const f = () => vi.mocked(fetch);
const bodyOf = (call: number) => JSON.parse(String((f().mock.calls[call][1] as RequestInit).body));

beforeEach(() => {
  vi.stubGlobal("fetch", vi.fn());
});
afterEach(() => {
  vi.unstubAllGlobals();
  vi.restoreAllMocks();
});

describe("端末の画面", () => {
  it("一覧を出す", async () => {
    f().mockResolvedValueOnce(json({ terminals: [T1] }));
    render(<Terminals />);
    expect(await screen.findByText("検証機")).toBeInTheDocument();
    expect(screen.getByText("http://a")).toBeInTheDocument();
  });

  it("全部入れるまで登録できず、登録したら一覧を読み直す", async () => {
    const user = userEvent.setup();
    f().mockResolvedValueOnce(json({ terminals: [] }))
      .mockResolvedValueOnce(json({ ...T1 }, 201))
      .mockResolvedValueOnce(json({ terminals: [T1] }));
    render(<Terminals />);
    await screen.findByText("端末がない");
    await user.type(screen.getByLabelText("名前"), "検証機");
    await user.type(screen.getByLabelText("agent_url"), "http://a");
    expect(screen.getByRole("button", { name: "登録" })).toBeDisabled();
    await user.type(screen.getByLabelText("token"), "tok");
    await user.click(screen.getByRole("button", { name: "登録" }));
    expect(await screen.findByText("http://a")).toBeInTheDocument();
    expect(f().mock.calls[1][0]).toBe("/api/terminals");
    expect(bodyOf(1)).toEqual({ name: "検証機", agent_url: "http://a", token: "tok" });
    expect(screen.getByLabelText("名前")).toHaveValue("");
  });

  it("409 を画面に出し、入力は残す", async () => {
    const user = userEvent.setup();
    f().mockResolvedValueOnce(json({ terminals: [T1] }))
      .mockResolvedValueOnce(json({ error: { code: "conflict", message: "name が重なっている" } }, 409));
    render(<Terminals />);
    await screen.findByText("検証機");
    await user.type(screen.getByLabelText("名前"), "検証機");
    await user.type(screen.getByLabelText("agent_url"), "http://b");
    await user.type(screen.getByLabelText("token"), "tok");
    await user.click(screen.getByRole("button", { name: "登録" }));
    expect(await screen.findByText(/name が重なっている（409）/)).toBeInTheDocument();
    expect(screen.getByLabelText("agent_url")).toHaveValue("http://b");
  });

  it("更新は変えた項目だけ送り、token が空なら送らない", async () => {
    const user = userEvent.setup();
    f().mockResolvedValueOnce(json({ terminals: [T1] }))
      .mockResolvedValueOnce(json({ ...T1, name: "新名" }))
      .mockResolvedValueOnce(json({ terminals: [{ ...T1, name: "新名" }] }));
    render(<Terminals />);
    await screen.findByText("検証機");
    await user.click(screen.getByRole("button", { name: "編集" }));
    const name = screen.getByLabelText("名前（編集）");
    await user.clear(name);
    await user.type(name, "新名");
    await user.click(screen.getByRole("button", { name: "保存" }));
    expect(await screen.findByText("新名")).toBeInTheDocument();
    expect(f().mock.calls[1][0]).toBe("/api/terminals/t1");
    expect((f().mock.calls[1][1] as RequestInit).method).toBe("PUT");
    expect(bodyOf(1)).toEqual({ name: "新名" });
  });

  it("token を入れたら送る", async () => {
    const user = userEvent.setup();
    f().mockResolvedValueOnce(json({ terminals: [T1] }))
      .mockResolvedValueOnce(json(T1))
      .mockResolvedValueOnce(json({ terminals: [T1] }));
    render(<Terminals />);
    await screen.findByText("検証機");
    await user.click(screen.getByRole("button", { name: "編集" }));
    await user.type(screen.getByLabelText("token（編集）"), "new");
    await user.click(screen.getByRole("button", { name: "保存" }));
    await waitFor(() => expect(f()).toHaveBeenCalledTimes(3));
    expect(bodyOf(1)).toEqual({ token: "new" });
  });

  it("消すのは確認してから", async () => {
    const user = userEvent.setup();
    const confirm = vi.spyOn(window, "confirm").mockReturnValueOnce(false).mockReturnValueOnce(true);
    f().mockResolvedValueOnce(json({ terminals: [T1] }))
      .mockResolvedValueOnce(new Response(null, { status: 204 }))
      .mockResolvedValueOnce(json({ terminals: [] }));
    render(<Terminals />);
    await screen.findByText("検証機");
    await user.click(screen.getByRole("button", { name: "消す" }));
    expect(f()).toHaveBeenCalledTimes(1);
    await user.click(screen.getByRole("button", { name: "消す" }));
    expect(await screen.findByText("端末がない")).toBeInTheDocument();
    expect(confirm).toHaveBeenCalledTimes(2);
    expect(f().mock.calls[1][0]).toBe("/api/terminals/t1");
    expect((f().mock.calls[1][1] as RequestInit).method).toBe("DELETE");
  });
});

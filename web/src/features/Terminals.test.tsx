import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, beforeEach, vi } from "vitest";
import { Terminals } from "./Terminals";

function json(body: unknown, status = 200): Response {
  return new Response(JSON.stringify(body), { status, headers: { "Content-Type": "application/json" } });
}
const T1 = { terminal_id: "t1", name: "検証機", agent_url: "http://a", app_settings_dir: "" };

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

  it("設定フォルダーを入れたら登録で送り、一覧に出す", async () => {
    const user = userEvent.setup();
    const T2 = { ...T1, app_settings_dir: "\\\\srv\\cfg" };
    f().mockResolvedValueOnce(json({ terminals: [] }))
      .mockResolvedValueOnce(json(T2, 201))
      .mockResolvedValueOnce(json({ terminals: [T2] }));
    render(<Terminals />);
    await screen.findByText("端末がない");
    await user.type(screen.getByLabelText("名前"), "検証機");
    await user.type(screen.getByLabelText("agent_url"), "http://a");
    await user.type(screen.getByLabelText("token"), "tok");
    await user.type(screen.getByLabelText("設定フォルダー"), "\\\\srv\\cfg");
    await user.click(screen.getByRole("button", { name: "登録" }));
    expect(await screen.findByText("\\\\srv\\cfg")).toBeInTheDocument();
    expect(bodyOf(1)).toEqual({ name: "検証機", agent_url: "http://a", token: "tok", app_settings_dir: "\\\\srv\\cfg" });
  });

  it("設定フォルダーを更新で送る（空にもできる）", async () => {
    const user = userEvent.setup();
    const T2 = { ...T1, app_settings_dir: "C:\\old" };
    f().mockResolvedValueOnce(json({ terminals: [T2] }))
      .mockResolvedValueOnce(json(T1))
      .mockResolvedValueOnce(json({ terminals: [T1] }));
    render(<Terminals />);
    await screen.findByText("C:\\old");
    await user.click(screen.getByRole("button", { name: "編集" }));
    await user.clear(screen.getByLabelText("設定フォルダー（編集）"));
    await user.click(screen.getByRole("button", { name: "保存" }));
    await waitFor(() => expect(f()).toHaveBeenCalledTimes(3));
    expect(bodyOf(1)).toEqual({ app_settings_dir: "" });
  });

  describe("キーマップ", () => {
    const detail = (extra: object) => json({ ...T1, keymap: [], screen_keymap: [], keymap_error: null, ...extra });

    it("表で見せ、重なりは目立たせてキーを — にする", async () => {
      const user = userEvent.setup();
      f().mockResolvedValueOnce(json({ terminals: [T1] })).mockResolvedValueOnce(
        detail({
          keymap: [
            { name: "編集", key: "VK_F2", conflict: false },
            { name: "取消", key: null, conflict: true },
          ],
        }),
      );
      render(<Terminals />);
      await screen.findByText("検証機");
      await user.click(screen.getByRole("button", { name: "キーマップ" }));
      expect(await screen.findByText("VK_F2")).toBeInTheDocument();
      expect(f().mock.calls[1][0]).toBe("/api/terminals/t1");
      const row = screen.getByText("取消").closest("tr");
      expect(row).toHaveTextContent("—");
      expect(row).toHaveTextContent("重なり");
      expect(row).toHaveClass("table-danger");
      expect(screen.getByText("編集", { selector: "td" }).closest("tr")).not.toHaveClass("table-danger");
    });

    it("画面ごとの割り当てを画面ごとに見せる", async () => {
      const user = userEvent.setup();
      f().mockResolvedValueOnce(json({ terminals: [T1] })).mockResolvedValueOnce(
        detail({
          keymap: [{ name: "新規", key: null, conflict: true }],
          screen_keymap: [
            { screen: "list", name: "新規", key: "VK_F1" },
            { screen: "edit", name: "新規", key: "VK_F5" },
          ],
        }),
      );
      render(<Terminals />);
      await screen.findByText("検証機");
      await user.click(screen.getByRole("button", { name: "キーマップ" }));
      const list = await screen.findByLabelText("画面：list");
      expect(list).toHaveTextContent("VK_F1");
      expect(list).not.toHaveTextContent("VK_F5");
      expect(screen.getByLabelText("画面：edit")).toHaveTextContent("VK_F5");
      expect(screen.getByText(/画面」を指定して押す/)).toBeInTheDocument();
    });

    it("keymap_error を警告に出す", async () => {
      const user = userEvent.setup();
      f().mockResolvedValueOnce(json({ terminals: [T1] }))
        .mockResolvedValueOnce(detail({ keymap_error: "フォルダーがない" }));
      render(<Terminals />);
      await screen.findByText("検証機");
      await user.click(screen.getByRole("button", { name: "キーマップ" }));
      expect(await screen.findByText(/フォルダーがない/)).toBeInTheDocument();
    });

    it("空で理由もなければ、設定フォルダーが未設定と出す", async () => {
      const user = userEvent.setup();
      f().mockResolvedValueOnce(json({ terminals: [T1] })).mockResolvedValueOnce(detail({}));
      render(<Terminals />);
      await screen.findByText("検証機");
      await user.click(screen.getByRole("button", { name: "キーマップ" }));
      expect(await screen.findByText(/設定フォルダーが未設定/)).toBeInTheDocument();
    });

    it("更新したら、見せているキーマップを取り直す", async () => {
      const user = userEvent.setup();
      f().mockResolvedValueOnce(json({ terminals: [T1] }))
        .mockResolvedValueOnce(detail({}))
        .mockResolvedValueOnce(json(T1))
        .mockResolvedValueOnce(json({ terminals: [T1] }))
        .mockResolvedValueOnce(detail({ keymap: [{ name: "編集", key: "VK_F2", conflict: false }] }));
      render(<Terminals />);
      await screen.findByText("検証機");
      await user.click(screen.getByRole("button", { name: "キーマップ" }));
      await screen.findByText(/設定フォルダーが未設定/);
      await user.click(screen.getByRole("button", { name: "取り込み直す" }));
      expect(await screen.findByText("VK_F2")).toBeInTheDocument();
      expect(bodyOf(2)).toEqual({ app_settings_dir: "" });
    });
  });
});

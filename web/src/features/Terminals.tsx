import { useCallback, useEffect, useRef, useState } from "react";
import { createTerminal, deleteTerminal, listTerminals, updateTerminal } from "../api/terminals";
import type { CreateTerminalRequest, TerminalView, UpdateTerminalRequest } from "../api/types";
import { ActionButton, DataTable, ErrorNotice, TextInput } from "../ui";
import { KeymapView } from "./KeymapView";

interface Draft {
  name: string;
  agentUrl: string;
  token: string;
  settingsDir: string;
}
const EMPTY: Draft = { name: "", agentUrl: "", token: "", settingsDir: "" };

function messageOf(e: unknown): string {
  return e instanceof Error ? e.message : "不明なエラー";
}

export function Terminals() {
  const [terminals, setTerminals] = useState<TerminalView[]>([]);
  const [error, setError] = useState<string | null>(null);
  const [adding, setAdding] = useState<Draft>(EMPTY);
  const [editingId, setEditingId] = useState<string | null>(null);
  const [editing, setEditing] = useState<Draft>(EMPTY);
  const [keymapId, setKeymapId] = useState<string | null>(null);
  const [keymapRev, setKeymapRev] = useState(0);
  const alive = useRef(true);

  const reload = useCallback(async () => {
    try {
      const list = await listTerminals();
      if (alive.current) setTerminals(list);
    } catch (e) {
      if (alive.current) setError(messageOf(e));
    }
  }, []);

  useEffect(() => {
    alive.current = true;
    // eslint-disable-next-line react-hooks/set-state-in-effect
    void reload();
    return () => {
      alive.current = false;
    };
  }, [reload]);

  // 失敗したら理由を出して、入力はそのまま残す
  const attempt = async (job: () => Promise<void>): Promise<boolean> => {
    setError(null);
    try {
      await job();
      if (alive.current) setKeymapRev((n) => n + 1);
      await reload();
      return true;
    } catch (e) {
      if (alive.current) setError(messageOf(e));
      return false;
    }
  };

  const add = async () => {
    const ok = await attempt(async () => {
      const req: CreateTerminalRequest = { name: adding.name, agent_url: adding.agentUrl, token: adding.token };
      if (adding.settingsDir !== "") req.app_settings_dir = adding.settingsDir;
      await createTerminal(req);
    });
    if (ok && alive.current) setAdding(EMPTY);
  };

  const startEdit = (t: TerminalView) => {
    setEditingId(t.terminal_id);
    setEditing({ name: t.name, agentUrl: t.agent_url, token: "", settingsDir: t.app_settings_dir });
  };

  const save = async (t: TerminalView) => {
    const req: UpdateTerminalRequest = {};
    if (editing.name !== t.name) req.name = editing.name;
    if (editing.agentUrl !== t.agent_url) req.agent_url = editing.agentUrl;
    if (editing.settingsDir !== t.app_settings_dir) req.app_settings_dir = editing.settingsDir;
    if (editing.token !== "") req.token = editing.token;
    if (Object.keys(req).length === 0) {
      setEditingId(null);
      return;
    }
    const ok = await attempt(async () => {
      await updateTerminal(t.terminal_id, req);
    });
    if (ok && alive.current) setEditingId(null);
  };

  const remove = async (t: TerminalView) => {
    if (!window.confirm(`端末「${t.name}」を消す？`)) return;
    await attempt(() => deleteTerminal(t.terminal_id));
    if (keymapId === t.terminal_id) setKeymapId(null);
  };

  const reimport = (t: TerminalView) => attempt(async () => {
    await updateTerminal(t.terminal_id, { app_settings_dir: t.app_settings_dir });
  });

  const keymapTerminal = terminals.find((t) => t.terminal_id === keymapId);

  const addable = adding.name !== "" && adding.agentUrl !== "" && adding.token !== "";
  const savable = editing.name !== "" && editing.agentUrl !== "";

  return (
    <div>
      {error && <ErrorNotice message={error} />}
      <DataTable>
        <thead>
          <tr>
            <th>名前</th>
            <th>agent_url</th>
            <th>設定フォルダー</th>
            <th>token</th>
            <th>操作</th>
          </tr>
        </thead>
        <tbody>
          {terminals.map((t) =>
            editingId === t.terminal_id ? (
              <tr key={t.terminal_id}>
                <td>
                  <TextInput label="名前（編集）" value={editing.name} onChange={(v) => setEditing({ ...editing, name: v })} />
                </td>
                <td>
                  <TextInput
                    label="agent_url（編集）"
                    value={editing.agentUrl}
                    onChange={(v) => setEditing({ ...editing, agentUrl: v })}
                  />
                </td>
                <td>
                  <TextInput
                    label="設定フォルダー（編集）"
                    placeholder="省略可"
                    value={editing.settingsDir}
                    onChange={(v) => setEditing({ ...editing, settingsDir: v })}
                  />
                </td>
                <td>
                  <TextInput
                    label="token（編集）"
                    type="password"
                    placeholder="空なら今のまま"
                    value={editing.token}
                    onChange={(v) => setEditing({ ...editing, token: v })}
                  />
                </td>
                <td className="d-flex gap-2">
                  <ActionButton label="保存" small disabled={!savable} onClick={() => save(t)} />
                  <ActionButton label="やめる" small variant="secondary" onClick={() => setEditingId(null)} />
                </td>
              </tr>
            ) : (
              <tr key={t.terminal_id}>
                <td>{t.name}</td>
                <td>{t.agent_url}</td>
                <td>{t.app_settings_dir}</td>
                <td>（表示しない）</td>
                <td className="d-flex gap-2">
                  <ActionButton label="キーマップ" small variant="secondary" onClick={() => setKeymapId(t.terminal_id)} />
                  <ActionButton label="編集" small variant="secondary" onClick={() => startEdit(t)} />
                  <ActionButton label="消す" small variant="danger" onClick={() => remove(t)} />
                </td>
              </tr>
            ),
          )}
          {terminals.length === 0 && (
            <tr>
              <td colSpan={5}>端末がない</td>
            </tr>
          )}
        </tbody>
      </DataTable>
      {keymapTerminal && (
        <KeymapView
          terminalId={keymapTerminal.terminal_id}
          terminalName={keymapTerminal.name}
          rev={keymapRev}
          onReimport={() => reimport(keymapTerminal)}
          onClose={() => setKeymapId(null)}
        />
      )}
      <h2 className="h5">端末を登録する</h2>
      <div className="d-flex gap-2 mb-3 align-items-center">
        <TextInput label="名前" value={adding.name} onChange={(v) => setAdding({ ...adding, name: v })} />
        <TextInput label="agent_url" value={adding.agentUrl} onChange={(v) => setAdding({ ...adding, agentUrl: v })} />
        <TextInput label="設定フォルダー" placeholder="設定フォルダー（省略可）" value={adding.settingsDir} onChange={(v) => setAdding({ ...adding, settingsDir: v })} />
        <TextInput label="token" type="password" value={adding.token} onChange={(v) => setAdding({ ...adding, token: v })} />
        <ActionButton label="登録" disabled={!addable} onClick={add} />
      </div>
    </div>
  );
}

import { useCallback, useEffect, useRef, useState } from "react";
import { createTerminal, deleteTerminal, listTerminals, updateTerminal } from "../api/terminals";
import type { TerminalView, UpdateTerminalRequest } from "../api/types";
import { ActionButton, DataTable, ErrorNotice, TextInput } from "../ui";

interface Draft {
  name: string;
  agentUrl: string;
  token: string;
}
const EMPTY: Draft = { name: "", agentUrl: "", token: "" };

function messageOf(e: unknown): string {
  return e instanceof Error ? e.message : "不明なエラー";
}

export function Terminals() {
  const [terminals, setTerminals] = useState<TerminalView[]>([]);
  const [error, setError] = useState<string | null>(null);
  const [adding, setAdding] = useState<Draft>(EMPTY);
  const [editingId, setEditingId] = useState<string | null>(null);
  const [editing, setEditing] = useState<Draft>(EMPTY);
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
      await reload();
      return true;
    } catch (e) {
      if (alive.current) setError(messageOf(e));
      return false;
    }
  };

  const add = async () => {
    const ok = await attempt(async () => {
      await createTerminal({ name: adding.name, agent_url: adding.agentUrl, token: adding.token });
    });
    if (ok && alive.current) setAdding(EMPTY);
  };

  const startEdit = (t: TerminalView) => {
    setEditingId(t.terminal_id);
    setEditing({ name: t.name, agentUrl: t.agent_url, token: "" });
  };

  const save = async (t: TerminalView) => {
    const req: UpdateTerminalRequest = {};
    if (editing.name !== t.name) req.name = editing.name;
    if (editing.agentUrl !== t.agent_url) req.agent_url = editing.agentUrl;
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
  };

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
                <td>（表示しない）</td>
                <td className="d-flex gap-2">
                  <ActionButton label="編集" small variant="secondary" onClick={() => startEdit(t)} />
                  <ActionButton label="消す" small variant="danger" onClick={() => remove(t)} />
                </td>
              </tr>
            ),
          )}
          {terminals.length === 0 && (
            <tr>
              <td colSpan={4}>端末がない</td>
            </tr>
          )}
        </tbody>
      </DataTable>
      <h2 className="h5">端末を登録する</h2>
      <div className="d-flex gap-2 mb-3 align-items-center">
        <TextInput label="名前" value={adding.name} onChange={(v) => setAdding({ ...adding, name: v })} />
        <TextInput label="agent_url" value={adding.agentUrl} onChange={(v) => setAdding({ ...adding, agentUrl: v })} />
        <TextInput label="token" type="password" value={adding.token} onChange={(v) => setAdding({ ...adding, token: v })} />
        <ActionButton label="登録" disabled={!addable} onClick={add} />
      </div>
    </div>
  );
}

import { useEffect, useState } from "react";
import { getTerminal } from "../api/terminals";
import type { TerminalDetail } from "../api/types";
import { ActionButton, DataTable, ErrorNotice, MutedText, StatusBadge, TableRow, WarningNotice } from "../ui";

interface Props {
  terminalId: string;
  terminalName: string;
  // 登録・更新のたびに増える。変わったら取り直す
  rev: number;
  onReimport: () => void;
  onClose: () => void;
}

type Loaded = { key: string; detail: TerminalDetail } | { key: string; error: string };

export function KeymapView({ terminalId, terminalName, rev, onReimport, onClose }: Props) {
  const [loaded, setLoaded] = useState<Loaded | null>(null);
  const key = `${terminalId}:${rev}`;

  useEffect(() => {
    let alive = true;
    getTerminal(terminalId).then(
      (detail) => {
        if (alive) setLoaded({ key, detail });
      },
      (e) => {
        if (alive) setLoaded({ key, error: e instanceof Error ? e.message : "不明なエラー" });
      },
    );
    return () => {
      alive = false;
    };
  }, [terminalId, key]);

  const current = loaded !== null && loaded.key === key ? loaded : null;

  return (
    <section className="mb-4" aria-label="キーマップ">
      <div className="d-flex gap-2 align-items-center mb-2">
        <h2 className="h5 mb-0">キーマップ：{terminalName}</h2>
        <ActionButton label="取り込み直す" small variant="secondary" onClick={onReimport} />
        <ActionButton label="閉じる" small variant="secondary" onClick={onClose} />
      </div>
      {current === null && <MutedText>読み込み中</MutedText>}
      {current !== null && "error" in current && <ErrorNotice message={current.error} />}
      {current !== null && "detail" in current && <Keymap detail={current.detail} />}
    </section>
  );
}

function Keymap({ detail }: { detail: TerminalDetail }) {
  const { keymap, keymap_error: err } = detail;
  const screens = [...new Set(detail.screen_keymap.map((k) => k.screen))];
  const conflicts = keymap.filter((k) => k.conflict).length;
  return (
    <>
      {err && <WarningNotice>キーマップを読めなかった：{err}</WarningNotice>}
      {!err && keymap.length === 0 && <MutedText>キーマップが空（設定フォルダーが未設定）</MutedText>}
      {conflicts > 0 && (
        <WarningNotice>
          名前が重なっているキーが {conflicts} 件ある。重なった名前は、press_key で「画面」を指定して押す。画面を指定しないと流せない。
        </WarningNotice>
      )}
      {keymap.length > 0 && (
        <DataTable>
          <thead>
            <tr>
              <th>キー名</th>
              <th>キー（VK）</th>
              <th>重なり</th>
            </tr>
          </thead>
          <tbody>
            {keymap.map((k) => (
              <TableRow key={k.name} tone={k.conflict ? "danger" : undefined}>
                <td>{k.name}</td>
                <td>{k.key ?? "—"}</td>
                <td>{k.conflict ? <StatusBadge label="重なり" tone="danger" /> : ""}</td>
              </TableRow>
            ))}
          </tbody>
        </DataTable>
      )}
      {screens.map((screen) => (
        <div key={screen} aria-label={`画面：${screen}`}>
          <h3 className="h6 mt-3">画面：{screen}</h3>
          <DataTable>
            <thead>
              <tr>
                <th>キー名</th>
                <th>キー（VK）</th>
              </tr>
            </thead>
            <tbody>
              {detail.screen_keymap
                .filter((k) => k.screen === screen)
                .map((k) => (
                  <TableRow key={k.name}>
                    <td>{k.name}</td>
                    <td>{k.key ?? "—"}</td>
                  </TableRow>
                ))}
            </tbody>
          </DataTable>
        </div>
      ))}
    </>
  );
}

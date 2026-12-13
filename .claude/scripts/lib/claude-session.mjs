// 仕事のセッション（claude -p）を立てる・続ける・消す。task-session.mjs と autopilot.mjs が使う。
// 決まりは .claude/skills/unattended/SKILL.md にある。
//
// 利用の上限に当たったら、戻る時刻まで待って、同じセッションに「止まったところから続けて」を渡す。
// 見分け方：stream-json に流れる rate_limit_event の status が "rejected" なら上限（"allowed_warning" は上限に近い知らせで、上限ではない）。戻る時刻はその resetsAt。
// それがなくても、エラーで終わり、API のエラーが 429 か、返答が上限のときの短い文（LIMIT_TEXT）なら上限とみなし、
// 戻る時刻が分からないので UNKNOWN_RESET_WAIT_MS 待って試す。どちらにも当たらないエラーは、ただのエラーとして返す。
import { execFileSync, spawn } from "node:child_process";
import { createWriteStream, existsSync, mkdirSync, readdirSync, readFileSync, writeFileSync } from "node:fs";
import { dirname, join, resolve } from "node:path";
import { fileURLToPath } from "node:url";

// リポジトリの根（このファイルの三つ上）。ドライブ名は大文字にして起動する（vitest と worktree のため）
export const ROOT = resolve(dirname(fileURLToPath(import.meta.url)), "..", "..", "..").replace(/^[a-z]:/, (d) => d.toUpperCase());
export const SESSIONS = join(ROOT, "local", "sessions");
mkdirSync(SESSIONS, { recursive: true });

export const CONTINUE_PROMPT = "利用の上限で止まっていた。上限が戻ったので、止まったところから続けて。止まっていた担当があれば、同じ担当に続きを頼む。";
const UNKNOWN_RESET_WAIT_MS = Number(process.env.BOTLER_UNKNOWN_RESET_WAIT_MS ?? 30 * 60 * 1000); // 試すときだけ短くする
const RESET_MARGIN_MS = Number(process.env.BOTLER_RESET_MARGIN_MS ?? 2 * 60 * 1000); // 試すときだけ短くする
// 返答の本文に当てるのは、上限のときの短い文だけ（仕事の中身の「rate limit」や「PR #429」に当てないため）
const LIMIT_TEXT = /usage limit reached|hit your (usage )?limit/i;
// claude -p が、返答を終えたあと裏の担当を待つ上限。超えると担当を止める（既定は 10 分で、作業者には短い）。
// 0（いつまでも待つ）にはしない（担当が固まると、autopilot も止まったままになるため）
const BG_WAIT_CEILING_MS = 2 * 60 * 60 * 1000;

// 試すときは BOTLER_CLAUDE_CMD に、claude の代わりに起動するコマンドを JSON の配列で入れる（例：["node","fake-claude.mjs"]）
const CLAUDE_CMD = process.env.BOTLER_CLAUDE_CMD ? JSON.parse(process.env.BOTLER_CLAUDE_CMD) : ["claude"];

const git = (...a) => execFileSync("git", ["-C", ROOT, ...a], { encoding: "utf8", stdio: ["ignore", "pipe", "pipe"], windowsHide: true });
const recordPath = (name) => join(SESSIONS, `${name}.json`);
export const readRecord = (name) => JSON.parse(readFileSync(recordPath(name), "utf8"));
const writeRecord = (rec) => writeFileSync(recordPath(rec.name), JSON.stringify(rec, null, 2) + "\n");
export const alive = (pid) => {
  if (!pid) return false;
  try {
    process.kill(pid, 0);
    return true;
  } catch {
    return false;
  }
};

// 名前か ID から、記録を引く
export function findRecord(key) {
  if (existsSync(recordPath(key))) return readRecord(key);
  for (const f of readdirSync(SESSIONS).filter((f) => f.endsWith(".json"))) {
    try {
      const rec = JSON.parse(readFileSync(join(SESSIONS, f), "utf8"));
      if (rec.sessionId === key) return rec;
    } catch {}
  }
  // worktree を分ける前（2026-11-29 まで）に本体の作業フォルダで立てたセッションは、記録がないので本体で続ける
  if (/^[0-9a-f-]{36}$/.test(key)) return { name: key, worktree: ROOT, sessionId: key, legacy: true };
  return undefined;
}

export function removeSession(key) {
  const rec = findRecord(key);
  if (!rec) throw new Error(`記録がない：${key}`);
  if (alive(rec.pid)) throw new Error(`まだ動いている（pid ${rec.pid}）`);
  if (rec.worktree === ROOT) throw new Error("本体の作業フォルダは消さない（worktree を分ける前のセッション）");
  if (existsSync(rec.worktree)) git("worktree", "remove", rec.worktree);
  writeRecord({ ...rec, removed: new Date().toISOString(), pid: undefined });
  return rec.worktree;
}

function createRecord(name) {
  if (!/^[a-z0-9][a-z0-9-]*$/.test(name)) throw new Error("名前は英小文字・数字・- だけにする");
  if (existsSync(recordPath(name))) throw new Error(`同じ名前の記録がある：${recordPath(name)}。別の名前にする`);
  const worktree = join(ROOT, ".claude", "worktrees", `task-${name}`);
  try {
    git("fetch", "--quiet", "origin", "main");
  } catch {
    console.error("origin から main を取れなかった。手元の origin/main から切る");
  }
  git("worktree", "add", "--detach", worktree, "origin/main");
  const rec = { name, worktree, created: new Date().toISOString() };
  writeRecord(rec);
  return rec;
}

function systemPromptFile(rec) {
  const text = [
    readFileSync(join(ROOT, ".claude", "skills", "unattended", "task-session.md"), "utf8"),
    `# このセッションの場所\n\n* 本体の作業フォルダ：${ROOT}\n* このセッションの worktree：${rec.worktree}\n* 名前：${rec.name}\n`,
  ].join("\n\n");
  const file = join(SESSIONS, `${rec.name}.system.md`);
  writeFileSync(file, text);
  return file;
}

// claude を一回起動して、終わり方を返す。{ kind: "ok" | "limit" | "error", result, sessionId, resetsAt, cost, turns, detail }
function runOnce(rec, prompt, resume, model) {
  return new Promise((resolveRun) => {
    const cliArgs = [
      "-p",
      "--output-format", "stream-json",
      "--verbose",
      "--permission-mode", "auto",
      "--model", model, // --resume でも付ける（付けないと既定のモデルで続く）
      "--append-system-prompt-file", systemPromptFile(rec),
    ];
    if (resume) cliArgs.push("--resume", rec.sessionId);
    else cliArgs.push("--name", rec.name);

    const log = createWriteStream(join(SESSIONS, `${rec.name}.jsonl`), { flags: "a" });
    const [cmd, ...pre] = CLAUDE_CMD;
    // windowsHide：autopilot は窓なしで動くので、隠さないと claude の黒い窓が出る（閉じるとセッションが切れる）
    const env = { ...process.env, CLAUDE_CODE_PRINT_BG_WAIT_CEILING_MS: String(BG_WAIT_CEILING_MS) };
    const child = spawn(cmd, [...pre, ...cliArgs], { cwd: rec.worktree, env, stdio: ["pipe", "pipe", "inherit"], windowsHide: true });
    writeRecord({ ...rec, pid: child.pid });
    child.stdin.end(prompt);

    let buf = "";
    // 最後の返答のあとに、num_turns が 0 で result が空の result 行が出ることがある（--resume のときなど）。
    // そのため、result が空でない result 行の最後を返答とし、空のものは別に覚えておく
    let result;
    let lastEmpty;
    let limitInfo; // 最後の rate_limit_event のうち、rejected のもの
    let sessionId = rec.sessionId;
    child.stdout.on("data", (chunk) => {
      log.write(chunk);
      buf += chunk;
      let nl;
      while ((nl = buf.indexOf("\n")) >= 0) {
        const line = buf.slice(0, nl);
        buf = buf.slice(nl + 1);
        let ev;
        try {
          ev = JSON.parse(line);
        } catch {
          continue;
        }
        if (ev.session_id) sessionId = ev.session_id;
        if (ev.type === "rate_limit_event") {
          const info = ev.rate_limit_info ?? {};
          // 上限で断られたのは rejected だけ。allowed_warning は「上限に近い」の知らせで、止められてはいない
          limitInfo = info.status === "rejected" ? info : undefined;
        }
        if (ev.type === "result") {
          if (typeof ev.result === "string" && ev.result.trim() !== "") result = ev;
          else lastEmpty = ev;
        }
      }
    });

    child.on("close", (code) => {
      log.end();
      writeRecord({ ...rec, sessionId, pid: undefined });
      const last = result ?? lastEmpty;
      const base = { sessionId, cost: last?.total_cost_usd, turns: last?.num_turns, code };
      const failed = !result || result.is_error || code !== 0;
      if (failed && limitInfo) {
        resolveRun({ ...base, kind: "limit", resetsAt: limitInfo.resetsAt ? limitInfo.resetsAt * 1000 : undefined, detail: limitInfo.rateLimitType ?? limitInfo.status });
        return;
      }
      const body = String(last?.result ?? "");
      const textLimit = body.length < 300 && LIMIT_TEXT.test(body);
      if (failed && (textLimit || last?.api_error_status === 429 || /rate_limit/i.test(String(last?.subtype ?? "")))) {
        // 「...|<UNIX 秒>」の形で戻る時刻が付いていれば使う
        const at = Number(body.match(/\|(\d{10})\b/)?.[1]);
        resolveRun({ ...base, kind: "limit", resetsAt: at ? at * 1000 : undefined, detail: (body || String(last?.api_error_status ?? "")).trim().slice(0, 200) });
        return;
      }
      if (!result) {
        resolveRun({ ...base, kind: "error", detail: lastEmpty ? "中身のある返答がなく、空の result だけが返った" : `結果が返らなかった（終了コード ${code}）` });
        return;
      }
      resolveRun({ ...base, kind: result.is_error ? "error" : "ok", result: result.result, detail: result.is_error ? "is_error" : undefined });
    });
  });
}

// 時計で待つ。スリープの間も時刻で数えるため、setTimeout の長い一回にせず、一分ごとに今の時刻を見る
export async function waitUntil(time, { onTick } = {}) {
  while (Date.now() < time) {
    onTick?.(time - Date.now());
    await new Promise((r) => setTimeout(r, Math.min(60_000, Math.max(1_000, time - Date.now()))));
  }
}

// セッションを立てるか続け、上限に当たったら待って続ける。
// opts: { name?, resumeKey?, prompt, model = "sonnet", maxLimitRetries = 6, onLimitWait?: async (untilMs, info) => void, log? }
// onLimitWait を渡すと、待つのはその中でする（autopilot が、待つ間に PC をスリープさせるため）
export async function runSession({ name, resumeKey, prompt, maxLimitRetries = 6, onLimitWait, log = console.error, model = "sonnet" }) {
  let rec;
  if (resumeKey) {
    rec = findRecord(resumeKey);
    if (!rec?.sessionId) throw new Error(`続ける記録がない：${resumeKey}（local/sessions/<名前>.json）`);
    if (rec.removed || !existsSync(rec.worktree)) throw new Error(`worktree がもうない：${rec.worktree}`);
    if (alive(rec.pid) && rec.pid !== process.pid) throw new Error(`同じセッションがまだ動いている（pid ${rec.pid}）。終わってから続ける`);
  } else {
    rec = createRecord(name);
  }

  let out = await runOnce(rec, prompt, Boolean(resumeKey), model);
  let retries = 0;
  while (out.kind === "limit" && retries < maxLimitRetries) {
    retries += 1;
    rec = { ...findRecord(rec.name), name: rec.name, sessionId: out.sessionId ?? rec.sessionId };
    if (!rec.sessionId) break; // 一言も返らずに止まったときは、続けるセッションがない
    const until = (out.resetsAt ?? Date.now() + UNKNOWN_RESET_WAIT_MS) + RESET_MARGIN_MS;
    log(`利用の上限で止まった（${out.detail ?? "?"}）。${new Date(until).toLocaleString()} まで待って続ける（${retries}/${maxLimitRetries}）`);
    if (onLimitWait) await onLimitWait(until, out);
    else await waitUntil(until);
    out = await runOnce(rec, CONTINUE_PROMPT, true, model);
  }
  return { ...out, name: rec.name, limitRetries: retries };
}

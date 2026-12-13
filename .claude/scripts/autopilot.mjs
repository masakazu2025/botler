// 人がいない間に、仕事のセッション（claude -p）を一つ回し、終わったら報告を書く。
// 始め方：node .claude/scripts/autopilot.mjs --name <名前> --prompt-file <ファイル> [--background] [--sleep-when-done] [--model <名前>] [--dry-run]
//   前の続き：--resume <名前> [--prompt-file <ファイル>]（ファイルがなければ「止まったところから続けて」）
//   --background：自分を切り離して起動し直し、すぐ返る（Bash のツールの時間切れで切られないため）
//   --dry-run：セッションを立てずに、スリープ解除タイマーが使えるかと、人が使っているとみなすかを出す
// 試すとき：claude の代わりは BOTLER_CLAUDE_CMD（lib/claude-session.mjs）
//
// * 利用の上限は lib/claude-session.mjs が見分けて、戻る時刻まで待って続ける。長く待つときは、起こすタイマーが使えればスリープして待つ
// * 終わったら報告を local/autopilot/ に書き、--sleep-when-done なら、人が使っていないのを確かめてスリープする
// 決まりは .claude/skills/unattended/SKILL.md にある。数の決めはこのファイルの定数だけに置く。
import { spawn } from "node:child_process";
import { appendFileSync, mkdirSync, readFileSync, writeFileSync } from "node:fs";
import { join } from "node:path";
import { fileURLToPath } from "node:url";
import { CONTINUE_PROMPT, ROOT, runSession, waitUntil } from "./lib/claude-session.mjs";
import { summarizeUsage, usageTable } from "./lib/usage.mjs";
import { idleSeconds, keepAwake, personUsing, scheduleWake, sleepNow, unscheduleWake, wakeTimersAllowed } from "./lib/power.mjs";

const IDLE_MIN = 15; // 人が触ってからこれだけ経っていなければ、スリープしない
const SLEEP_WAIT_MIN = 20; // 上限でこれより長く待つときだけ、スリープして待つ

const args = process.argv.slice(2);
const flag = (k) => args.includes(k);
const opt = (k, d) => {
  const i = args.indexOf(k);
  return i >= 0 ? args[i + 1] : d;
};
const NAME = opt("--name");
const RESUME = opt("--resume");
const PROMPT_FILE = opt("--prompt-file");
const MODEL = opt("--model", "sonnet");
const SLEEP_WHEN_DONE = flag("--sleep-when-done");
const DRY = flag("--dry-run");

const DIR = join(ROOT, "local", "autopilot");
mkdirSync(DIR, { recursive: true });
const LOG = join(DIR, "autopilot.log");

if (!DRY && ((!NAME && !RESUME) || (!PROMPT_FILE && !RESUME))) {
  console.error("--name と --prompt-file か、--resume <名前> が要る（試すだけなら --dry-run）");
  process.exit(2);
}

if (flag("--background")) {
  const rest = args.filter((a) => a !== "--background");
  // 経過は log() が LOG に書くので、出力は捨てる
  const child = spawn(process.execPath, [fileURLToPath(import.meta.url), ...rest], { detached: true, stdio: "ignore", windowsHide: true, cwd: ROOT });
  child.unref();
  console.log(`切り離して始めた（pid ${child.pid}）。経過：${LOG}`);
  process.exit(0);
}

// 仕事のセッションと、その中の担当に「人がいない間」と知らせる
process.env.BOTLER_UNATTENDED = "1";

const log = (msg) => {
  const line = `${new Date().toISOString()} ${msg}`;
  console.error(line);
  appendFileSync(LOG, line + "\n");
};

let stopAwake = () => {};
async function onLimitWait(until) {
  const longWait = until - Date.now() > SLEEP_WAIT_MIN * 60_000;
  const wake = wakeTimersAllowed();
  const usingNow = personUsing(IDLE_MIN);
  if (SLEEP_WHEN_DONE && longWait && wake.allowed && !usingNow.using) {
    log(`上限で ${new Date(until).toLocaleString()} まで待つ。起こすタスクを置いてスリープする`);
    scheduleWake(until - 60_000);
    stopAwake();
    sleepNow();
    stopAwake = keepAwake(); // 起きたらすぐ。タイマーで起きて入力がないと、Windows はすぐ寝直すため
    await waitUntil(until);
    unscheduleWake();
    return;
  }
  if (SLEEP_WHEN_DONE && longWait) log(`起きたまま待つ（${!wake.allowed ? "スリープ解除タイマーが「有効」でない" : usingNow.why}）`);
  await waitUntil(until);
}

function writeReport(name, out, reason, sleepNote) {
  const wake = wakeTimersAllowed();
  const lines = [
    `# 人がいない間の回し方の報告（${new Date().toLocaleString()}）`,
    "",
    `セッション：${name}`,
    `止まった理由：${reason}`,
    "",
    "## 最後の返答",
    "",
    out.kind === "ok" ? String(out.result ?? "").trim() : `（返答なし：${out.kind} ${out.detail ?? ""}）`,
    "",
    `上限で待った回数：${out.limitRetries ?? 0}`,
    "",
    "## 使用量（そのセッションを始めてからの合計で、前の回の分も入る）",
    "",
    usageTable(summarizeUsage(join(ROOT, "local", "sessions", `${name}.jsonl`))),
    "",
    "## PC の設定とスリープ",
    "",
    wake.allowed ? "* スリープ解除タイマーは使える" : `* スリープ解除タイマーが「有効」でない（AC の値 ${wake.ac}）。上限で長く待つときもスリープしない`,
    sleepNote ? `* ${sleepNote}` : "",
    "",
  ];
  const file = join(DIR, `report-${new Date().toISOString().replace(/[:.]/g, "-")}.md`);
  writeFileSync(file, lines.join("\n"));
  return file;
}

async function main() {
  if (DRY) {
    const w = wakeTimersAllowed();
    const u = personUsing(IDLE_MIN);
    console.log(`スリープ解除タイマー：${w.allowed ? "使える" : `使えない（AC の値 ${w.ac}）`}。人が使っているとみなすか：${u.using}（${u.why}、${idleSeconds()} 秒）`);
    return;
  }
  const prompt = PROMPT_FILE ? readFileSync(PROMPT_FILE, "utf8") : CONTINUE_PROMPT;
  log(`${RESUME ? "続ける" : "始めた"}：${RESUME ?? NAME}、モデル ${MODEL}${SLEEP_WHEN_DONE ? "、終わったらスリープ" : ""}`);

  let out;
  try {
    out = await runSession({ name: NAME, resumeKey: RESUME, prompt, model: MODEL, onLimitWait, log });
  } catch (e) {
    out = { kind: "error", detail: e.message, name: RESUME ?? NAME };
  }
  const name = out.name ?? RESUME ?? NAME;
  const reason = out.kind === "ok" ? "ok：セッションが返答して終わった" : `${out.kind}：${out.detail ?? "?"}`;
  log(`止めた：${reason}`);

  let sleepNote = "";
  const using = personUsing(IDLE_MIN);
  if (SLEEP_WHEN_DONE) {
    if (!using.using) sleepNote = `スリープした（${using.why}）`;
    else if (using.why === "触ってからの時間が読めない") sleepNote = "触ってからの時間が読めないので、スリープしなかった";
    else sleepNote = `報告を書いたときは人が使っていた（${using.why}）。触らなくなったらスリープする`;
  }
  const report = writeReport(name, out, reason, sleepNote);
  log(`報告：${report}`);
  console.log(report);
  if (!SLEEP_WHEN_DONE) return;
  // 人が使っている（読めないときも含む）間はスリープしない。使わなくなるまで待つ
  for (let u = using; u.using; u = personUsing(IDLE_MIN)) {
    if (u.why === "触ってからの時間が読めない") {
      log("触ってからの時間が読めないので、スリープしない");
      return;
    }
    await new Promise((r) => setTimeout(r, 5 * 60_000));
  }
  log("スリープする");
  stopAwake();
  sleepNow();
}

if (!DRY) {
  unscheduleWake(); // 前の回が落ちて残した起こすタスクを消す
  stopAwake = keepAwake();
}
try {
  await main();
} catch (e) {
  log(`落ちた：${e.stack ?? e.message}`);
  process.exitCode = 1;
} finally {
  stopAwake();
  if (!DRY) unscheduleWake();
}

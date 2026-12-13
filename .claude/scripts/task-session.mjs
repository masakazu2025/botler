// 窓口のセッションが、仕事一つのために新しいセッション（仕事のセッション）を立てる。
// 使い方：
//   node .claude/scripts/task-session.mjs --name <名前> --prompt-file <頼むことのファイル>
//   node .claude/scripts/task-session.mjs --resume <名前かセッションの ID> --prompt-file <答えのファイル>
//   node .claude/scripts/task-session.mjs --continue <名前かセッションの ID>   （上限などで切られたあと、止まったところから続ける）
//   node .claude/scripts/task-session.mjs --remove <名前>
//   どれにも --model <名前> を付けられる（既定は sonnet）
// セッションごとに worktree（.claude/worktrees/task-<名前>/）を作ってそこで起動する。同時に何本立ててもぶつからないため。
// 利用の上限で止まったら、戻る時刻まで待って、同じセッションに続きを頼む（lib/claude-session.mjs）。
// 経過は local/sessions/<名前>.jsonl に、名前・ID・worktree の対応は local/sessions/<名前>.json に書き、
// 標準出力には ID と最後の返答だけを出す。決まりは .claude/skills/unattended/SKILL.md にある。
import { readFileSync } from "node:fs";
import { CONTINUE_PROMPT, removeSession, runSession } from "./lib/claude-session.mjs";

const args = process.argv.slice(2);
const opt = (k) => {
  const i = args.indexOf(k);
  return i >= 0 ? args[i + 1] : undefined;
};
const fail = (msg, code = 2) => {
  console.error(msg);
  process.exit(code);
};

const removeName = opt("--remove");
if (removeName) {
  try {
    console.log(`消した：${removeSession(removeName)}`);
    process.exit(0);
  } catch (e) {
    fail(e.message);
  }
}

const name = opt("--name");
const continueKey = opt("--continue");
const resumeKey = opt("--resume") ?? continueKey;
const promptFile = opt("--prompt-file");
const model = opt("--model") ?? "sonnet";
if ((!promptFile && !continueKey) || (!name && !resumeKey)) fail("--prompt-file と、--name か --resume のどちらかが要る（続けるだけなら --continue、消すときは --remove）");

let out;
try {
  out = await runSession({ name, resumeKey, model, prompt: promptFile ? readFileSync(promptFile, "utf8") : CONTINUE_PROMPT });
} catch (e) {
  fail(e.message);
}

console.log(`name: ${out.name}  session_id: ${out.sessionId ?? "?"}`);
console.log(`cost_usd: ${out.cost ?? "?"}  turns: ${out.turns ?? "?"}  kind: ${out.kind}  limit_retries: ${out.limitRetries}`);
console.log("----");
if (out.kind === "ok") {
  console.log(out.result);
} else {
  console.log(out.kind === "limit" ? `（利用の上限で止まったまま：${out.detail ?? "?"}）` : `（エラー：${out.detail ?? "?"}）`);
  console.error(`ログ：local/sessions/${out.name}.jsonl`);
  process.exit(1);
}

// 仕事のセッションの記録（local/sessions/<名前>.jsonl、claude の stream-json）から、使用量を担当ごとに足す。
// 担当のメッセージには、呼んだ Agent の tool_use の id が parent_tool_use_id として付く。
// 一つのメッセージは中身の塊ごとに何行にも出るので、message.id ごとに一度だけ数える。
// 行に付く出力の数は書き始めの値のまま増えないので、担当ごとの表には出力を出さない（出力はモデルごとの表で見る）。
// モデルごとの合計と金額の目安は、最後の result 行の modelUsage（セッションを始めてからの合計）を使う。
import { existsSync, readFileSync } from "node:fs";
import { resolve } from "node:path";
import { fileURLToPath } from "node:url";

const add = (a, u) => {
  a.input += (u.input_tokens ?? 0) + (u.cache_creation_input_tokens ?? 0);
  a.cacheRead += u.cache_read_input_tokens ?? 0;
  a.output += u.output_tokens ?? 0;
};
const empty = () => ({ calls: 0, messages: 0, input: 0, cacheRead: 0, output: 0, models: new Set() });

// 返す形：{ roles: [{ role, calls, messages, input, cacheRead, output（目安にならない）, models }], models: { 名前: { input, cacheRead, output, costUSD } }, costUSD }
// role は担当の種類（subagent_type）。仕事のセッションそのものは「仕事のセッション」
export function summarizeUsage(jsonlPath) {
  const roles = new Map();
  const models = {};
  let costUSD = 0;
  if (!existsSync(jsonlPath)) return { roles: [], models, costUSD };

  const agentOf = new Map(); // Agent の tool_use の id → 担当の種類
  const seen = new Map(); // message.id → { role, model, usage }
  const roleOf = (name) => {
    if (!roles.has(name)) roles.set(name, empty());
    return roles.get(name);
  };

  for (const line of readFileSync(jsonlPath, "utf8").split("\n")) {
    let ev;
    try {
      ev = JSON.parse(line);
    } catch {
      continue;
    }
    if (ev.type === "assistant" && ev.message) {
      const parent = ev.parent_tool_use_id;
      const role = parent ? (agentOf.get(parent) ?? "担当（種類が分からない）") : "仕事のセッション";
      for (const c of Array.isArray(ev.message.content) ? ev.message.content : []) {
        if (c.type === "tool_use" && (c.name === "Agent" || c.name === "Task") && !agentOf.has(c.id)) {
          const type = c.input?.subagent_type ?? "general-purpose";
          agentOf.set(c.id, type);
          roleOf(type).calls += 1;
        }
      }
      const id = ev.message.id ?? `${seen.size}:${line.length}`;
      if (ev.message.usage) {
        const u = ev.message.usage;
        const prev = seen.get(id);
        // 同じメッセージの行のうち、出力がいちばん進んだ usage を使う（途中の行は出力が少ない）
        if (!prev || (u.output_tokens ?? 0) >= (prev.usage.output_tokens ?? 0)) seen.set(id, { role, model: ev.message.model, usage: u });
      }
    }
    // result 行の値は、セッションを始めてからの合計（同じ値が何行も出て、--resume でも前の分を引き継ぐ）。最後の行だけを使う
    if (ev.type === "result" && ev.modelUsage) {
      costUSD = ev.total_cost_usd ?? 0;
      for (const k of Object.keys(models)) delete models[k];
      for (const [m, u] of Object.entries(ev.modelUsage)) {
        models[m] = {
          input: (u.inputTokens ?? 0) + (u.cacheCreationInputTokens ?? 0),
          cacheRead: u.cacheReadInputTokens ?? 0,
          output: u.outputTokens ?? 0,
          costUSD: u.costUSD ?? 0,
        };
      }
    }
  }
  for (const { role, model, usage } of seen.values()) {
    const r = roleOf(role);
    r.messages += 1;
    if (model) r.models.add(model);
    add(r, usage);
  }
  const list = [...roles].map(([role, r]) => ({ role, ...r, models: [...r.models] }));
  list.sort((a, b) => b.input + b.output - (a.input + a.output));
  return { roles: list, models, costUSD };
}

const k = (n) => (n >= 1000 ? `${Math.round(n / 1000)}k` : String(n));

// 報告に入れる Markdown の表
export function usageTable({ roles, models, costUSD }) {
  if (!roles.length) return "記録がない";
  const lines = [
    "| 担当 | 呼んだ回数 | 応答の数 | 入力（キャッシュ読みを除く） | キャッシュ読み | モデル |",
    "| --- | --- | --- | --- | --- | --- |",
    ...roles.map((r) => `| ${r.role} | ${r.calls || "-"} | ${r.messages} | ${k(r.input)} | ${k(r.cacheRead)} | ${r.models.map((m) => m.replace(/^claude-/, "")).join("・")} |`),
    "",
    "| モデル | 入力（キャッシュ読みを除く） | キャッシュ読み | 出力 | 金額の目安（USD） |",
    "| --- | --- | --- | --- | --- |",
    ...Object.entries(models).map(([m, t]) => `| ${m.replace(/^claude-/, "")} | ${k(t.input)} | ${k(t.cacheRead)} | ${k(t.output)} | ${t.costUSD.toFixed(2)} |`),
    "",
    `金額の目安の合計：${costUSD.toFixed(2)} USD（API の値段での換算。利用の枠の減り方の目安）`,
  ];
  return lines.join("\n");
}

// 途中で見るとき：node .claude/scripts/lib/usage.mjs local/sessions/<名前>.jsonl
if (process.argv[1] && fileURLToPath(import.meta.url) === resolve(process.argv[1]) && process.argv[2]) {
  console.log(usageTable(summarizeUsage(process.argv[2])));
}

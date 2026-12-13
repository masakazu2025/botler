import { parseScenario } from "./stepFields";

const click = { tool: "click", arguments: { x: 1, y: 2 } };

describe("parseScenario", () => {
  it("配列を読む", () => {
    const r = parseScenario(JSON.stringify([click, { tool: "wait", arguments: { ms: 5 } }]));
    expect(r.ok && r.steps.map((s) => [s.tool, s.values])).toEqual([
      ["click", { x: "1", y: "2" }],
      ["wait", { ms: "5" }],
    ]);
  });

  it("{steps} を読む", () => {
    const r = parseScenario(JSON.stringify({ steps: [{ tool: "press_key", arguments: { key: "VK_O" } }] }));
    expect(r.ok && r.steps[0].values).toEqual({ key: "VK_O" });
  });

  it.each([
    ["{", "JSON として読めません"],
    ['{"a":1}', "配列"],
    ["[1]", "1 番目の STEP：オブジェクトではありません"],
    [JSON.stringify([click, { tool: "zoom", arguments: {} }]), "2 番目の STEP：tool が知らないもの"],
    [JSON.stringify([click, click, { tool: "click", arguments: { x: "a", y: 1 } }]), "3 番目の STEP：x が数でない"],
    [JSON.stringify([{ tool: "click", arguments: { x: 1 } }]), "1 番目の STEP：y がありません"],
    [JSON.stringify([{ tool: "press_key", arguments: { key: 3 } }]), "key が文字列でない"],
    [JSON.stringify([{ tool: "click" }]), "arguments"],
  ])("悪い形 %s", (text, msg) => {
    const r = parseScenario(text);
    expect(!r.ok && r.message).toContain(msg);
  });
});

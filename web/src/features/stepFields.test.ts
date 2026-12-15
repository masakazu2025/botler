import { newDraft, parseScenario, toSpec } from "./stepFields";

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

describe("press_key の key と name", () => {
  it("name で書ける", () => {
    const d = { ...newDraft("press_key"), values: { name: "編集" } };
    expect(toSpec(d)).toEqual({ tool: "press_key", arguments: { name: "編集" } });
  });

  it("既定は key", () => {
    const d = { ...newDraft("press_key"), values: { key: "VK_F2" } };
    expect(toSpec(d)).toEqual({ tool: "press_key", arguments: { key: "VK_F2" } });
  });

  it("シナリオの name を読む", () => {
    const r = parseScenario(JSON.stringify([{ tool: "press_key", arguments: { name: "編集" } }]));
    expect(r.ok && r.steps[0].values).toEqual({ name: "編集" });
  });

  it("name に画面を入れると arguments に screen が入る", () => {
    const d = { ...newDraft("press_key"), values: { name: "新規", screen: "list" } };
    expect(toSpec(d)).toEqual({ tool: "press_key", arguments: { name: "新規", screen: "list" } });
  });

  it("画面が空なら screen を入れない", () => {
    const d = { ...newDraft("press_key"), values: { name: "新規", screen: "" } };
    expect(toSpec(d)).toEqual({ tool: "press_key", arguments: { name: "新規" } });
  });

  it("読み込んだシナリオの screen が戻る", () => {
    const r = parseScenario(JSON.stringify([{ tool: "press_key", arguments: { name: "新規", screen: "list" } }]));
    expect(r.ok && r.steps[0].values).toEqual({ name: "新規", screen: "list" });
  });

  it("key と screen の組み合わせは断る", () => {
    const r = parseScenario(JSON.stringify([{ tool: "press_key", arguments: { key: "VK_F1", screen: "list" } }]));
    expect(!r.ok && r.message).toContain("screen");
  });

  it.each([[{}], [{ key: "VK_F2", name: "編集" }]])("key か name の一方でないと断る %j", (args) => {
    const r = parseScenario(JSON.stringify([{ tool: "press_key", arguments: args }]));
    expect(!r.ok && r.message).toContain("どちらか一方");
  });
});

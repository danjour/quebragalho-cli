import assert from "node:assert/strict";
import { mkdtempSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { test } from "node:test";
import { fileURLToPath } from "node:url";
import {
  QG,
  QGAbortError,
  QGBinaryNotFoundError,
  QGProtocolError,
  QGRunError,
  buildArgs,
  type QGEvent,
} from "../src/index.ts";
import { mcpEnv } from "../src/args.ts";

const fake = fileURLToPath(new URL("./fixtures/fake-qg.mjs", import.meta.url));
const qg = (mode: string, extra: Record<string, string> = {}) =>
  new QG({ binary: fake, env: { FAKE_MODE: mode, ...extra } });

test("run aggregates text, usage, changed files and warnings", async () => {
  const result = await qg("ok").run("hi");
  assert.equal(result.text, "hello");
  assert.equal(result.status, "success");
  assert.equal(result.exitCode, 0);
  assert.equal(result.sessionId, "s1");
  assert.deepEqual(result.usage, {
    promptTokens: 10,
    completionTokens: 2,
    cachedInputTokens: 0,
    totalTokens: 12,
    costUsd: 0.5,
    costBrl: 2.5,
  });
  assert.deepEqual(result.permissionDenials, [
    { id: "p1", tool: "exec_command", reason: "network access requires approval", riskLevel: "critical", categories: ["network", "shell"] },
  ]);
  assert.deepEqual(result.changedFiles, ["a.txt", "b.txt"]);
  assert.deepEqual(result.warnings, ["careful"]);
});

test("stream yields typed events in order", async () => {
  const types: string[] = [];
  const deltas: string[] = [];
  const run = qg("ok").stream("hi");
  for await (const event of run) {
    types.push(event.type);
    if (event.type === "text") deltas.push(event.delta);
  }
  assert.equal(types[0], "run_start");
  assert.equal(types.at(-1), "run_end");
  assert.equal(deltas.join(""), "hello");
  assert.equal((await run.result()).text, "hello");
});

test("prompt goes on stdin, key in env, flags on argv", async () => {
  const result = await qg("echo-args").run("segredo? não", {
    model: "kimi-k3",
    plan: true,
    enabledTools: ["read_file", "grep"],
    resume: true,
    apiKey: undefined,
  } as never);
  const seen = JSON.parse(result.text);
  assert.equal(seen.prompt.content, "segredo? não");
  assert.equal(seen.prompt.type, "message");
  assert.ok(!seen.argv.includes("segredo? não"));
  assert.deepEqual(seen.argv.slice(0, 5), ["exec", "--input-format", "stream-json", "--output-format", "stream-json"]);
  assert.ok(seen.argv.includes("--plan"));
  assert.equal(seen.argv[seen.argv.indexOf("--enabled-tools") + 1], "read_file,grep");
  assert.equal(seen.key, null);

  const keyed = await new QG({ binary: fake, apiKey: "qg-sk-test", env: { FAKE_MODE: "echo-args" } }).run("x");
  assert.equal(JSON.parse(keyed.text).key, "qg-sk-test");
  assert.ok(!JSON.parse(keyed.text).argv.includes("qg-sk-test"));

  const env = { FAKE_MODE: "echo-args", QG_MCP_SERVERS: "-mcp.json" };
  const mcp = await new QG({ binary: fake, env }).run("x", { mcpConfig: '{"mcpServers": {}}', extraArgs: ["--"] });
  const argv = JSON.parse(mcp.text).argv;
  assert.deepEqual(argv.slice(0, 2), ["exec", "--mcp-config=-mcp.json"]);
  assert.equal(argv.at(-1), "--");
});

test("images are base64-encoded", async () => {
  const result = await qg("echo-args").run({
    text: "see",
    images: [{ mediaType: "image/png", data: new Uint8Array([1, 2, 3]) }],
  });
  assert.deepEqual(JSON.parse(result.text).prompt.images, [{ mediaType: "image/png", data: "AQID" }]);
});

test("non-success status rejects with QGRunError carrying detail", async () => {
  await assert.rejects(qg("provider-error").run("x"), (err: unknown) => {
    assert.ok(err instanceof QGRunError);
    assert.equal(err.exitCode, 3);
    assert.equal(err.code, "provider_error");
    assert.equal(err.message, "boom");
    assert.equal(err.result.status, "error");
    return true;
  });
});

test("missing run_end is a protocol error with stderr", async () => {
  await assert.rejects(qg("no-run-end").run("x"), (err: unknown) => {
    assert.ok(err instanceof QGProtocolError);
    assert.match(err.message, /crashed/);
    return true;
  });
});

test("garbage and future schema versions are rejected", async () => {
  await assert.rejects(qg("garbage").run("x"), QGProtocolError);
  await assert.rejects(qg("future-schema").run("x"), /unsupported schemaVersion 3/);
});

test("missing binary gives an actionable error", async () => {
  await assert.rejects(new QG({ binary: "/nonexistent/qg" }).run("x"), QGBinaryNotFoundError);
});

test("AbortSignal stops a hung run", async () => {
  const controller = new AbortController();
  const run = qg("hang").stream("x", { signal: controller.signal });
  const seen: QGEvent[] = [];
  const done = (async () => {
    for await (const event of run) {
      seen.push(event);
      controller.abort();
    }
  })();
  await assert.rejects(done, QGAbortError);
  assert.equal(seen[0]?.type, "run_start");
});

test("breaking out of the stream kills the process", async () => {
  const run = qg("hang").stream("x");
  for await (const event of run) {
    assert.equal(event.type, "run_start");
    break;
  }
  await assert.rejects(run.result(), QGAbortError);
});


test("real qg binary emits the stream-json error contract", async (t) => {
  const binary = process.env.QG_BINARY;
  if (!binary) {
    t.skip("set QG_BINARY to a real qg binary to run the stream-json contract smoke");
    return;
  }
  const home = mkdtempSync(join(tmpdir(), "qg-contract-"));
  const cleanEnv = {
    HOME: home,
    USERPROFILE: home,
    XDG_CONFIG_HOME: join(home, "config"),
    XDG_DATA_HOME: join(home, "data"),
    XDG_STATE_HOME: join(home, "state"),
    XDG_CACHE_HOME: join(home, "cache"),
    APPDATA: join(home, "appdata"),
    LOCALAPPDATA: join(home, "local-appdata"),
    QG_CRED_STORAGE: "file",
    QG_API_KEY: "",
    QUEBRAGALHO_API_KEY: "",
    OPENAI_API_KEY: "",
    ANTHROPIC_API_KEY: "",
    GEMINI_API_KEY: "",
    GOOGLE_API_KEY: "",
    QG_PROVIDER: "",
    QG_PROVIDER_COMMAND: "",
  };
  await assert.rejects(new QG({ binary, env: cleanEnv }).run("hi"), (err: unknown) => {
    assert.ok(err instanceof QGRunError);
    assert.equal(err.exitCode, 3);
    assert.equal(err.code, "provider_error");
    assert.equal(err.result.status, "error");
    assert.match(err.message, /No provider configured/);
    return true;
  });
});

test("buildArgs omits unset options", () => {
  assert.deepEqual(buildArgs({}), ["exec", "--input-format", "stream-json", "--output-format", "stream-json"]);
  assert.deepEqual(buildArgs({ addDirs: ["/a", "/b"], worktree: "wt", fork: "s9" }).slice(5), [
    "--add-dir", "/a", "--add-dir", "/b", "--fork", "s9", "--worktree", "wt",
  ]);
});

test("buildArgs maps each parity exec flag on its own", () => {
  const flags = {
    permissionJudge: "--permission-judge",
    selfCorrect: "--self-correct",
    allowEscalation: "--allow-escalation",
    noCompletionGate: "--no-completion-gate",
  } as const;
  for (const [option, flag] of Object.entries(flags)) {
    const args = buildArgs({ [option]: true });
    assert.ok(args.includes(flag), `${option}: missing ${flag}`);
    for (const other of Object.values(flags)) {
      if (other !== flag) assert.ok(!args.includes(other), `${option}: unexpected ${other}`);
    }
  }
  const args = buildArgs({ mcpConfig: "mcp.json" });
  assert.equal(args[args.indexOf("--mcp-config") + 1], "mcp.json");
});

test("inline mcpConfig travels in QG_MCP_SERVERS, never argv", () => {
  const inline = '{"mcpServers": {"gh": {"headers": {"Authorization": "Bearer s3cret"}}}}';
  assert.ok(!buildArgs({ mcpConfig: inline }).join(" ").includes("s3cret"));
  let env: NodeJS.ProcessEnv = {};
  assert.deepEqual(mcpEnv(inline, env), []);
  assert.equal(env.QG_MCP_SERVERS, inline);
  env = { QG_MCP_SERVERS: "/etc/mcp.json" };
  assert.deepEqual(mcpEnv(inline, env), ["--mcp-config=/etc/mcp.json"]);
  assert.equal(env.QG_MCP_SERVERS, inline);
  env = { QG_MCP_SERVERS: '{"mcpServers": {"fs": {}}}' };
  mcpEnv(inline, env);
  assert.deepEqual(Object.keys(JSON.parse(env.QG_MCP_SERVERS!).mcpServers).sort(), ["fs", "gh"]);
  assert.throws(() => mcpEnv(inline, { QG_MCP_SERVERS: '{"mcpServers": {"gh": {}}}' }));
  env = { A: "1" };
  assert.deepEqual(mcpEnv("mcp.json", env), []);
  assert.deepEqual(env, { A: "1" });
});

test("mcpEnv validates both documents and never leaks their content", () => {
  const ok = '{"mcpServers": {"gh": {}}}';
  const bad = [
    '{"mcpServers": {"gh": {"headers": {"Authorization": s3cret}}}}',
    '{"mcpServer": {"docs": {}}}',
    '{"mcpServers": {}, "extra": 1}',
    '{"mcpServers": null}',
    '{"mcpServers": []}',
    "{}",
  ];
  for (const doc of bad) {
    for (const [config, existing, source] of [[doc, ok, "mcpConfig"], [ok, doc, "QG_MCP_SERVERS"]] as const) {
      assert.throws(() => mcpEnv(config, { QG_MCP_SERVERS: existing }), (error: Error) => {
        assert.ok(error.message.startsWith(`${source} `), error.message);
        assert.ok(!error.message.includes("s3cret"), error.message);
        assert.equal(error.cause, undefined);
        return true;
      }, doc);
    }
  }
});

test("mcpEnv compares own server names only", () => {
  const env: NodeJS.ProcessEnv = { QG_MCP_SERVERS: '{"mcpServers": {"fs": {}}}' };
  mcpEnv('{"mcpServers": {"toString": {}, "__proto__": {}}}', env);
  assert.deepEqual(Object.keys(JSON.parse(env.QG_MCP_SERVERS!).mcpServers).sort(), ["__proto__", "fs", "toString"]);
});

test("inline JSON after U+0085 stays out of argv and merges", () => {
  const inline = '\u0085{"mcpServers": {"gh": {"env": {"T": "s3cret"}}}}\u0085';
  assert.ok(!buildArgs({ mcpConfig: inline }).join(" ").includes("s3cret"));
  const env: NodeJS.ProcessEnv = { QG_MCP_SERVERS: inline };
  assert.deepEqual(mcpEnv('{"mcpServers": {"fs": {}}}', env), []);
  assert.deepEqual(Object.keys(JSON.parse(env.QG_MCP_SERVERS!).mcpServers).sort(), ["fs", "gh"]);
});

test("buildArgs omits falsy parity exec flags", () => {
  const args = buildArgs({
    permissionJudge: false,
    selfCorrect: false,
    allowEscalation: false,
    noCompletionGate: false,
    mcpConfig: "",
  });
  for (const flag of ["--permission-judge", "--self-correct", "--allow-escalation", "--no-completion-gate", "--mcp-config"]) {
    assert.ok(!args.includes(flag), `unexpected ${flag}`);
  }
});

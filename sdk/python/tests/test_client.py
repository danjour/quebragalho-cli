import asyncio
import json
import os
import tempfile
import unittest

from quebragalho import (
    QG,
    QGAbortError,
    QGBinaryNotFoundError,
    QGProtocolError,
    QGRunError,
    build_args,
)
from quebragalho.args import mcp_env

FAKE = os.path.join(os.path.dirname(__file__), "fixtures", "fake_qg.py")


def qg(mode, **kw):
    return QG(binary=FAKE, env={"FAKE_MODE": mode}, **kw)


class SyncTests(unittest.TestCase):
    def test_run_aggregates(self):
        r = qg("ok").run("hi")
        self.assertEqual((r.text, r.status, r.exit_code, r.session_id), ("hello", "success", 0, "s1"))
        self.assertEqual(r.usage.total_tokens, 12)
        self.assertEqual((r.usage.cost_usd, r.usage.cost_brl), (0.5, 2.5))
        self.assertEqual(len(r.permission_denials), 1)
        d = r.permission_denials[0]
        self.assertEqual((d.id, d.tool, d.risk_level, d.categories), ("p1", "exec_command", "critical", ["network", "shell"]))
        self.assertEqual(r.changed_files, ["a.txt", "b.txt"])
        self.assertEqual(r.warnings, ["careful"])
        self.assertTrue(r.ok)

    def test_stream_events(self):
        run = qg("ok").stream("hi")
        events = list(run)
        self.assertEqual(events[0]["type"], "run_start")
        self.assertEqual(events[-1]["type"], "run_end")
        self.assertEqual("".join(e["delta"] for e in events if e["type"] == "text"), "hello")
        self.assertEqual(run.result().text, "hello")

    def test_prompt_on_stdin_key_in_env(self):
        r = qg("echo-args", api_key="qg-sk-test").run("segredo? não", model="kimi-k3", plan=True, enabled_tools=["a", "b"])
        seen = json.loads(r.text)
        self.assertEqual(seen["prompt"]["content"], "segredo? não")
        self.assertNotIn("segredo? não", seen["argv"])
        self.assertNotIn("qg-sk-test", seen["argv"])
        self.assertEqual(seen["key"], "qg-sk-test")
        self.assertIn("--plan", seen["argv"])
        self.assertEqual(seen["argv"][seen["argv"].index("--enabled-tools") + 1], "a,b")

    def test_moved_mcp_path_precedes_extra_args(self):
        client = QG(binary=FAKE, env={"FAKE_MODE": "echo-args", "QG_MCP_SERVERS": "-mcp.json"})
        argv = json.loads(client.run("x", mcp_config='{"mcpServers": {}}', extra_args=["--"]).text)["argv"]
        self.assertEqual((argv[:2], argv[-1]), (["exec", "--mcp-config=-mcp.json"], "--"))

    def test_images_base64(self):
        r = qg("echo-args").run({"text": "see", "images": [{"mediaType": "image/png", "data": b"\x01\x02\x03"}]})
        self.assertEqual(json.loads(r.text)["prompt"]["images"], [{"mediaType": "image/png", "data": "AQID"}])

    def test_run_error(self):
        with self.assertRaises(QGRunError) as cm:
            qg("provider-error").run("x")
        self.assertEqual((cm.exception.exit_code, cm.exception.code, str(cm.exception)), (3, "provider_error", "boom"))

    def test_protocol_errors(self):
        with self.assertRaisesRegex(QGProtocolError, "crashed"):
            qg("no-run-end").run("x")
        with self.assertRaises(QGProtocolError):
            qg("garbage").run("x")
        with self.assertRaisesRegex(QGProtocolError, "schemaVersion 3"):
            qg("future-schema").run("x")

    def test_missing_binary(self):
        with self.assertRaises(QGBinaryNotFoundError):
            QG(binary="/nonexistent/qg").run("x")

    def test_abort(self):
        run = qg("hang").stream("x")
        with self.assertRaises(QGAbortError):
            for event in run:
                self.assertEqual(event["type"], "run_start")
                run.abort()

    def test_break_kills_process(self):
        with qg("hang").stream("x") as run:
            for _ in run:
                break
        self.assertIsNotNone(run._proc.returncode)


    def test_real_qg_binary_stream_json_error_contract(self):
        binary = os.environ.get("QG_BINARY")
        if not binary:
            self.skipTest("set QG_BINARY to a real qg binary to run the stream-json contract smoke")
        with tempfile.TemporaryDirectory(prefix="qg-contract-") as home:
            env = {
                "HOME": home,
                "USERPROFILE": home,
                "XDG_CONFIG_HOME": os.path.join(home, "config"),
                "XDG_DATA_HOME": os.path.join(home, "data"),
                "XDG_STATE_HOME": os.path.join(home, "state"),
                "XDG_CACHE_HOME": os.path.join(home, "cache"),
                "APPDATA": os.path.join(home, "appdata"),
                "LOCALAPPDATA": os.path.join(home, "local-appdata"),
                "QG_CRED_STORAGE": "file",
                "QG_API_KEY": "",
                "QUEBRAGALHO_API_KEY": "",
                "OPENAI_API_KEY": "",
                "ANTHROPIC_API_KEY": "",
                "GEMINI_API_KEY": "",
                "GOOGLE_API_KEY": "",
                "QG_PROVIDER": "",
                "QG_PROVIDER_COMMAND": "",
            }
            with self.assertRaises(QGRunError) as cm:
                QG(binary=binary, env=env).run("hi")
        self.assertEqual((cm.exception.exit_code, cm.exception.code), (3, "provider_error"))
        self.assertEqual(cm.exception.result.status, "error")
        self.assertIn("No provider configured", str(cm.exception))

    def test_build_args(self):
        self.assertEqual(build_args(), ["exec", "--input-format", "stream-json", "--output-format", "stream-json"])
        self.assertEqual(build_args(add_dirs=["/a"], fork="s9", worktree="wt")[5:], ["--fork", "s9", "--add-dir", "/a", "--worktree", "wt"])
        with self.assertRaises(TypeError):
            build_args(modle="x")

    def test_build_args_parity_flags(self):
        flags = {
            "permission_judge": "--permission-judge",
            "self_correct": "--self-correct",
            "allow_escalation": "--allow-escalation",
            "no_completion_gate": "--no-completion-gate",
        }
        for option, flag in flags.items():
            with self.subTest(option=option):
                args = build_args(**{option: True})
                self.assertIn(flag, args)
                for other in set(flags.values()) - {flag}:
                    self.assertNotIn(other, args)
        args = build_args(mcp_config="mcp.json")
        self.assertEqual(args[args.index("--mcp-config") + 1], "mcp.json")

    def test_inline_mcp_config_stays_out_of_argv(self):
        inline = '{"mcpServers": {"gh": {"headers": {"Authorization": "Bearer s3cret"}}}}'
        self.assertNotIn("s3cret", " ".join(build_args(mcp_config=inline)))
        env, extra = mcp_env(inline, {})
        self.assertEqual((env["QG_MCP_SERVERS"], extra), (inline, []))
        env, extra = mcp_env(inline, {"QG_MCP_SERVERS": "/etc/mcp.json"})
        self.assertEqual((env["QG_MCP_SERVERS"], extra), (inline, ["--mcp-config=/etc/mcp.json"]))
        env, _ = mcp_env(inline, {"QG_MCP_SERVERS": '{"mcpServers": {"fs": {}}}'})
        self.assertEqual(set(json.loads(env["QG_MCP_SERVERS"])["mcpServers"]), {"fs", "gh"})
        with self.assertRaises(ValueError):
            mcp_env(inline, {"QG_MCP_SERVERS": '{"mcpServers": {"gh": {}}}'})
        self.assertEqual(mcp_env("mcp.json", {"A": "1"}), ({"A": "1"}, []))

    def test_mcp_env_validates_both_documents_without_leaking(self):
        ok = '{"mcpServers": {"gh": {}}}'
        bad = [
            '{"mcpServers": {"gh": {"headers": {"Authorization": s3cret}}}}',
            '{"mcpServer": {"docs": {}}}',
            '{"mcpServers": {}, "extra": 1}',
            '{"mcpServers": null}',
            '{"mcpServers": []}',
            "{}",
        ]
        for doc in bad:
            for config, existing, source in ((doc, ok, "mcp_config"), (ok, doc, "QG_MCP_SERVERS")):
                with self.subTest(doc=doc, source=source):
                    with self.assertRaises(ValueError) as caught:
                        mcp_env(config, {"QG_MCP_SERVERS": existing})
                    self.assertTrue(str(caught.exception).startswith(source + " "), caught.exception)
                    self.assertNotIn("s3cret", str(caught.exception))
                    # JSONDecodeError keeps the whole input in .doc.
                    self.assertIsNone(caught.exception.__context__)

    def test_inline_json_after_nel_merges(self):
        inline = '\u0085{"mcpServers": {"gh": {"env": {"T": "s3cret"}}}}\u0085'
        self.assertNotIn("s3cret", " ".join(build_args(mcp_config=inline)))
        env, extra = mcp_env('{"mcpServers": {"fs": {}}}', {"QG_MCP_SERVERS": inline})
        self.assertEqual((set(json.loads(env["QG_MCP_SERVERS"])["mcpServers"]), extra), ({"fs", "gh"}, []))

    def test_build_args_omits_falsy_parity_flags(self):
        args = build_args(
            permission_judge=False,
            self_correct=False,
            allow_escalation=False,
            no_completion_gate=False,
            mcp_config=None,
        )
        for flag in ("--permission-judge", "--self-correct", "--allow-escalation", "--no-completion-gate", "--mcp-config"):
            self.assertNotIn(flag, args)


class AsyncTests(unittest.IsolatedAsyncioTestCase):
    async def test_arun(self):
        r = await qg("ok").arun("hi")
        self.assertEqual(r.text, "hello")

    async def test_astream(self):
        run = await qg("ok").astream("hi")
        types = [e["type"] async for e in run]
        self.assertEqual((types[0], types[-1]), ("run_start", "run_end"))
        self.assertTrue((await run.result()).ok)

    async def test_errors(self):
        with self.assertRaises(QGRunError):
            await qg("provider-error").arun("x")
        with self.assertRaises(QGProtocolError):
            await qg("no-run-end").arun("x")
        with self.assertRaises(QGBinaryNotFoundError):
            await QG(binary="/nonexistent/qg").arun("x")

    async def test_cancel_kills(self):
        run = await qg("hang").astream("x")
        async for _ in run:
            break
        run.abort()
        with self.assertRaises(QGAbortError):
            await run.result()


if __name__ == "__main__":
    unittest.main()

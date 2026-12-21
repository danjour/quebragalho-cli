from __future__ import annotations

import json
from typing import Any, Dict, List, Mapping, Optional, Sequence, Tuple, Union

MCP_SERVERS_ENV = "QG_MCP_SERVERS"

_SCALAR = {
    "model": "--model",
    "cwd": "--cwd",
    "mode": "--mode",
    "auto": "--auto",
    "permission_mode": "--permission-mode",
    "max_turns": "--max-turns",
    "reasoning_effort": "--reasoning-effort",
    "mcp_config": "--mcp-config",
    "fork": "--fork",
    "session_title": "--session-title",
}
_KNOWN = set(_SCALAR) | {
    "plan",
    "permission_judge",
    "self_correct",
    "allow_escalation",
    "no_completion_gate",
    "enabled_tools",
    "disabled_tools",
    "add_dirs",
    "resume",
    "worktree",
    "dangerously_skip_permissions",
    "extra_args",
}


def _check_mcp_config(value: Any) -> None:
    # Mirror the TS type (`mcpConfig?: string`): anything else would land on argv via str().
    if value is not None and not isinstance(value, str):
        raise TypeError(
            f"mcp_config must be a string (file path or inline JSON), got {type(value).__name__}; "
            "pass json.dumps(value) to serialize a dict"
        )


def build_args(**opts: Any) -> List[str]:
    """Translate keyword options into `qg exec` flags. The prompt travels on stdin, never argv."""
    unknown = set(opts) - _KNOWN
    if unknown:
        raise TypeError(f"unknown qg option(s): {', '.join(sorted(unknown))}")
    _check_mcp_config(opts.get("mcp_config"))
    args = ["exec", "--input-format", "stream-json", "--output-format", "stream-json"]
    for key, flag in _SCALAR.items():
        value = opts.get(key)
        if key == "mcp_config" and _inline_json(value):
            continue  # travels in QG_MCP_SERVERS: see mcp_env
        if value is not None and value != "":
            args += [flag, str(value)]
    if opts.get("plan"):
        args.append("--plan")
    for key, flag in (
        ("permission_judge", "--permission-judge"),
        ("self_correct", "--self-correct"),
        ("allow_escalation", "--allow-escalation"),
        ("no_completion_gate", "--no-completion-gate"),
    ):
        if opts.get(key):
            args.append(flag)
    for key, flag in (("enabled_tools", "--enabled-tools"), ("disabled_tools", "--disabled-tools")):
        tools: Optional[Sequence[str]] = opts.get(key)
        if tools:
            args += [flag, ",".join(tools)]
    for directory in opts.get("add_dirs") or []:
        args += ["--add-dir", str(directory)]
    resume: Union[str, bool, None] = opts.get("resume")
    if resume is True:
        args.append("--resume")
    elif resume:
        args += ["--resume", str(resume)]
    worktree: Union[str, bool, None] = opts.get("worktree")
    if worktree is True:
        args.append("--worktree")
    elif worktree:
        args += ["--worktree", str(worktree)]
    if opts.get("dangerously_skip_permissions"):
        args.append("--dangerously-skip-permissions")
    args += list(opts.get("extra_args") or [])
    return args


def _inline_json(value: Any) -> bool:
    return isinstance(value, str) and value.strip().startswith("{")


def _parse_servers(source: str, text: str) -> Dict[str, Any]:
    """Same shape check as qg. Messages never quote the document: it may hold credentials."""
    try:
        doc = json.loads(text)
    except ValueError:
        doc = None  # raise outside: JSONDecodeError carries the whole input in .doc
    if doc is None:
        raise ValueError(f"{source} is not valid JSON")
    if set(doc) != {"mcpServers"} or not isinstance(doc["mcpServers"], dict):
        raise ValueError(f'{source} must be {{"mcpServers": {{"<name>": {{...}}}}}} with no other keys')
    return doc["mcpServers"]


def mcp_env(mcp_config: Optional[str], env: Mapping[str, str]) -> Tuple[Dict[str, str], List[str]]:
    """Move an inline mcp_config into QG_MCP_SERVERS so credentials never reach argv.

    Returns the child env and the extra flags to add. An existing QG_MCP_SERVERS is kept:
    a file path moves to --mcp-config, inline JSON is merged (a repeated server name is refused).
    """
    _check_mcp_config(mcp_config)
    out = dict(env)
    if not _inline_json(mcp_config):
        return out, []
    existing = out.get(MCP_SERVERS_ENV, "").strip()
    out[MCP_SERVERS_ENV] = mcp_config
    if not existing:
        return out, []
    if not existing.startswith("{"):
        return out, [f"--mcp-config={existing}"]  # one token: the path may start with "-"
    servers = _parse_servers(MCP_SERVERS_ENV, existing)
    added = _parse_servers("mcp_config", mcp_config.strip())
    repeated = sorted(set(servers) & set(added))
    if repeated:
        raise ValueError(f"MCP server(s) defined in both {MCP_SERVERS_ENV} and mcp_config: {', '.join(repeated)}")
    out[MCP_SERVERS_ENV] = json.dumps({"mcpServers": {**servers, **added}})
    return out, []

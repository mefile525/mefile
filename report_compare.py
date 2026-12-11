"""Offline comparison of two ai-doctor JSON snapshots."""
import json
import re
from pathlib import Path


STATES = {
    "key_visible": "可见", "key_missing": "缺失", "key_format": "格式异常",
    "chatgpt_login": "ChatGPT 登录", "api_login": "API Key 登录", "login_unknown": "登录未确认",
    "target": "官方端点", "unsupported_endpoint": "非默认端点或服务商",
    "invalid_model": "模型标识无效", "config_invalid": "配置不可读", "profile_invalid": "profile 无效",
    "http_reached": "匿名端点可达", "authenticated": "已鉴权读取模型",
}
# IDs emitted by the collector. Keep actions local; report detail strings are never printed.
ACTIONS = {
    "key_missing": "在该进程的启动环境或 IDE 运行配置中提供 OPENAI_API_KEY，重新启动后复测。",
    "key_format": "检查密钥来源，移除多余空白或非 ASCII 字符。",
    "login_unknown": "在对应环境执行 codex login status，核对 CODEX_HOME 和登录状态。",
    "codex_cli": "检查 Codex CLI 安装、PATH 和启动超时。",
    "codex_version": "检查 PATH 选中的 Codex CLI 是否能执行 --version。",
    "config_invalid": "核对 CODEX_HOME 下 config.toml 的格式及权限。",
    "profile_invalid": "核对 config.toml 的 profile 名称及对应配置表。",
    "invalid_model": "检查 --model 使用的模型标识。",
    "unsupported_endpoint": "API 核对 OPENAI_BASE_URL，Codex 核对用户配置及 profile 中的服务商和地址。",
    "quota": "核对当前项目的用量、额度及账单。",
    "rate_limit": "降低并发并按服务提示重试。",
    "invalid_key": "核对启动环境中的密钥来源与所属项目。",
    "denied": "核对账号通知和项目权限，必要时用原报告的请求 ID 联系支持。",
    "model_access": "核对模型名称及当前项目对该模型的访问权限。",
    "unauthorized": "核对认证方式及当前项目配置。",
    "deactivated": "核对平台停用通知并联系支持。",
    "limit_unknown": "核对项目用量及服务返回的限流详情。",
    "http_error": "检查目标端点、服务状态及原报告的 HTTP 状态。",
    "transport": "按原报告的 curl 退出码检查客户端和网络配置。",
    "invalid_http": "检查代理是否拦截或替换了目标响应。",
    "curl_missing": "检查 curl 安装及运行环境中的 PATH。",
}


def read_report(path):
    data = json.loads(Path(path).read_text(encoding="utf-8-sig"))
    if not isinstance(data, dict) or data.get("mode") not in ("api", "codex"):
        raise ValueError
    rows = data.get("checks")
    if not isinstance(rows, list) or not rows:
        raise ValueError
    checks = {}
    for row in rows:
        if not isinstance(row, dict) or not isinstance(row.get("id"), str):
            raise ValueError
        if row["id"] in checks or row.get("level") not in ("异常", "信息", "通过"):
            raise ValueError
        checks[row["id"]] = row
    proxy = checks.get("proxy_env", {})
    if any(type(proxy.get(k)) is not bool for k in ("configured", "no_proxy")):
        raise ValueError
    return data["mode"], checks


def dimensions(mode, checks, actions):
    values = {}

    def group(title, ids, advice):
        for name in ids:
            if name in checks:
                values[title] = (STATES.get(name, name), advice)
                return

    proxy = checks["proxy_env"]
    present = {True: "已设置", False: "未设置"}
    values["代理环境"] = (
        f"HTTPS 代理{present[proxy['configured']]}，NO_PROXY {present[proxy['no_proxy']]}",
        "核对故障进程运行配置中的 HTTPS_PROXY、ALL_PROXY 和 NO_PROXY（含小写形式），重新启动后复测。",
    )
    if mode == "api":
        group("OPENAI_API_KEY", ("key_visible", "key_missing", "key_format"),
              "在各自的启动环境或 IDE 运行配置中核对密钥来源。")
    else:
        group("登录方式", ("chatgpt_login", "api_login", "login_unknown"),
              "核对两边的 CODEX_HOME 和 codex login status。")
        if "codex_version" in checks or "codex_cli" in checks:
            version = checks.get("codex_version", {}).get("version")
            values["Codex CLI"] = (version if isinstance(version, str) and re.fullmatch(r"[0-9][\w.-]{0,63}", version)
                                  else "版本未确认", "核对两个环境 PATH 实际选中的 codex 可执行文件。")
    group("服务配置", ("target", "unsupported_endpoint", "config_invalid", "profile_invalid", "invalid_model"),
          "核对服务地址、模型参数及生效的配置。")
    if "target" in checks:
        target = checks["target"]
        for field, title, hint in [
            ("endpoint", "目标地址", "检查登录方式和官方端点配置。"),
            ("model", "目标模型", "用相同的模型参数或 Codex profile 复测。"),
        ]:
            value = target.get(field)
            if not isinstance(value, str) or len(value) > 160 or not value.isprintable():
                raise ValueError
            values[title] = (value, hint)
    probe_mode = "未执行"
    result = None
    if "offline" in checks:
        probe_mode = "离线"
    elif "target" in checks:
        probe_mode = "匿名" if mode == "codex" or "anonymous" in checks else "携带凭据"
        result = next((row for k, row in reversed(checks.items())
                       if k in ("authenticated", "http_reached") or
                       (row["level"] == "异常" and k not in ("key_missing", "key_format"))), None)
    values["探测方式"] = (probe_mode, "在两边用相同参数重新生成报告。")
    if result:
        name = result["id"]
        evidence = STATES.get(name, name if name in actions else "未归类结果")
        for k in ("http", "curl_exit"):
            if type(result.get(k)) is int:
                evidence += f" {k}={result[k]}"
        values["请求结果"] = (evidence, actions.get(name, "在故障环境用相同参数复测。"))
    return values


def compare(terminal_path, ide_path, network_errors):
    actions = ACTIONS | dict(network_errors.values())
    reports = []
    for side, path in (("终端", terminal_path), ("IDE", ide_path)):
        try:
            mode, checks = read_report(path)
            reports.append((mode, checks, dimensions(mode, checks, actions)))
        except (OSError, ValueError, RecursionError):
            print(f"{side}报告无法读取或格式无效。请使用 ai-doctor api 或 codex 的 --json 输出。")
            return 2
    (mode, left, a), (other_mode, right, b) = reports
    if mode != other_mode:
        print("报告类型不同。请在终端和 IDE 都运行 api，或都运行 codex。")
        return 2
    print(f"{mode} 自检对比（终端 → IDE）")
    differences = 0
    shown_actions = set()
    same_probe = all(a.get(k) == b.get(k) for k in ("目标地址", "目标模型", "探测方式"))
    for title in a:
        if title not in b or a[title][0] == b[title][0]:
            continue
        if title == "请求结果" and not same_probe:
            print("请求条件不同，请统一目标和探测方式后再比较请求结果。")
            continue
        differences += 1
        shown_actions.add(b[title][1])
        print(f"  {title}：终端 {a[title][0]} → IDE {b[title][0]}。{b[title][1]}")
    for name in dict.fromkeys([*left, *right]):
        sides = [side for side, rows in (("终端", left), ("IDE", right))
                 if rows.get(name, {}).get("level") == "异常"]
        if not sides:
            continue
        if len(sides) == 1:
            differences += 1
        label = "共同异常" if len(sides) == 2 else sides[0] + " 异常"
        action = actions.get(name, "查看该侧原报告中的异常项和复测提示。")
        if sides != ["IDE"] or action not in shown_actions:
            print(f"  {label}：{action}")
    if not differences:
        print("报告中未发现可解释两边表现不同的差异。")
    return int(bool(differences))

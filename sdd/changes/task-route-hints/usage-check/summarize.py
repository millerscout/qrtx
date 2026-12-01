"""Print what one `claude -p --output-format stream-json` run used."""
import json
import sys

models, hooks, advisor, init, result = {}, 0, 0, {}, "no result"
denials, turns, millis = [], None, None
for line in open(sys.argv[1], errors="replace"):
    try:
        event = json.loads(line)
    except ValueError:
        continue
    if not isinstance(event, dict):
        continue
    if event.get("type") == "system":
        if str(event.get("subtype", "")).startswith("hook"):
            hooks += 1
        if event.get("subtype") == "init":
            init = event
    message = event.get("message")
    content = message.get("content") if isinstance(message, dict) else None
    if isinstance(content, list):
        for block in content:
            if not isinstance(block, dict):
                continue
            kind = str(block.get("type", ""))
            if (kind.endswith("tool_use") and block.get("name") == "advisor"):
                advisor += 1
    if event.get("type") == "result":
        result = event.get("subtype", "")
        if event.get("is_error"):
            result += " (error)"
        models = event.get("modelUsage") or {}
        denials = event.get("permission_denials") or []
        turns, millis = event.get("num_turns"), event.get("duration_ms")

print(f"result={result} start_model={init.get('model', '')} hook_events={hooks} advisor_calls={advisor}")
print(
    f"  turns={turns} duration_ms={millis} permission_denials={len(denials)} "
    f"permission_mode={init.get('permissionMode')} api_key_source={init.get('apiKeySource')}"
)
print(f"  tools={init.get('tools')}")
for denial in denials:
    print(f"  denied={json.dumps(denial)[:200]}")
for name, use in sorted(models.items()):
    print(
        f"  model={name} input={use.get('inputTokens')} output={use.get('outputTokens')} "
        f"cache_read={use.get('cacheReadInputTokens')} cache_write={use.get('cacheCreationInputTokens')}"
    )

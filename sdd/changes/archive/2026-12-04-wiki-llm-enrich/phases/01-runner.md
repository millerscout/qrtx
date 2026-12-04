# Phase command runner and cache

- [x] 1.1 Add `docs.llm.command` and `docs.llm.timeout` to `DocsConfig` in `docs_config.go` with settings that name a bad key; unset means off. covers S1. verify: `go test . -run LLMConfig`
- [x] 1.2 Write `docs_llm.go`: run the argv without a shell with the timeout, send one JSON request on stdin, read `{"text": ...}`, reject invalid JSON, over 8 KiB, or a `<!-- qrtx:` marker. kill the command's process group on timeout in `docs_llm_unix.go`, with a no-op in `docs_llm_windows.go`. covers S5,S6,S9. verify: `go test . -run LLM`
- [x] 1.3 Cache replies by hash of argv and request in `docs-llm-cache.json` in the tracker state directory; a hit makes no call, a failure keeps the last text. covers S3,S4,S5. verify: `go test . -run LLM`
  {: nodiff}

# Phase stderr

- [x] 3.1 In `tracker_exec.go` add `redactWriter` (an `io.WriteCloser` guarded by a mutex that buffers by line up to 1 MiB, replaces the token and gateway identity with `[redacted]`, withholds an overlong line, flushes the remainder on `Close` and ignores writes after it). verify: `go test . -run TestPluginStderrRedact` (new, in `tracker_stderr_test.go`) covers a token in one write, split across two writes, no final newline, and an overlong line. covers S7,S8
{: id="phase-03-task-1"}
- [ ] 3.2 In `runPlugin` wrap `stderr` with `redactWriter` only when `cred` carries a token or gateway, close it in a `defer` after the plugin exits, pass the original writer unwrapped when no credential was sent, and drop the "stderr is not scrubbed" comment. The wiki caller in `docs_wiki_exec.go` sends no credential and keeps passing `os.Stderr`. verify: `go test . -run TestPluginStderrRedact` also covers a run with no credential streaming a partial line immediately. covers S9
{: id="phase-03-task-2"}

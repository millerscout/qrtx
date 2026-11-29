# Phase Windows lock and hook check

- [x] 4.1 In `lock_windows.go`, `tryCreateLock` reads an existing lock's owner. Only a full `^\d+ [0-9a-f]{16}$` counts. When that pid has exited (`syscall.OpenProcess` fails, or `GetExitCodeProcess` is not 259), the lock is stale: it is re-read and removed only if it still holds the same owner. Anything else falls back to the 60s rule. Release the process handle in `TestDaemonAutostart`. Remove the `skipOnWindows` call from `TestDaemonAutostart`. verify: on `windows-latest` CI, `TestDaemonAutostart` passes, and a Windows-only unit test (`lock_windows_test.go`) shows that a lock naming an exited child's pid is taken over, a lock naming the test's own pid is not, and a half-written `12` waits for the 60s rule. covers S7
{: id="phase-04-task-1"}
- [x] 4.2 After installing, start a new Claude Code session in a qrtx project with the global hooks. Ask it to run `echo $QRTX_SESSION` and `qrtx sync status`, then record the result in Observed. If the variable is empty, add a follow-up slug to Deferred rather than changing hooks here. verify: the result is recorded in Observed. covers S4,S9
{: id="phase-04-task-2"}
- [x] 4.3 In `lock_windows.go`, `releaser` retries a failed `os.Remove` for up to 1s while the file still holds its owner string. verify: on `windows-latest` CI, a unit test in `lock_windows_test.go` that releases while the file is open for reading fails without the retry and passes with it. covers S10
{: id="phase-04-task-3"}

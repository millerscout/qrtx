Implement the Go package in this directory (module `usagecheck`, package `ledger`). The exported declarations in `ledger.go` are stubs. Keep their names and signatures. Use only the standard library.

Journal format, one entry per line: `YYYY-MM-DD account amount [memo...]`, fields separated by spaces or tabs.

- Blank lines and lines starting with `#` (after leading spaces) are skipped.
- The date must be a real calendar date.
- The account is one or more non-empty parts joined by `:`, such as `assets:bank`.
- The amount is an optional `-`, digits, and optionally a `.` followed by one or two digits. It is stored in cents. Anything else, or a value that does not fit in int64 cents, is an error.
- The memo is the rest of the line with surrounding space removed. It may be empty.

Behaviour:

1. `Parse` returns the entries in file order. The first bad line gives an error whose text starts with `line N:` (N counts every line from 1).
2. `Format` prints cents as `0.00`, `-0.05`, `12.30`, for every int64 value.
3. `Balances` sums amounts per account. `Rollup` returns a new map in which every account and every ancestor holds its own amount plus all of its descendants'. It does not change its argument.
4. `Open` reads the journal at path; a missing file is an empty journal and is not created by `Open`. A bad file is an error.
5. `Store.Append` validates the entry (same rules; the memo has no newline and no leading or trailing space) and then rewrites the file atomically: a temporary file in the same directory, then a rename. A rejected entry changes neither the file nor the store. `Append` is safe to call from many goroutines. A reopened store has the same entries.
6. `Store.Entries` returns a copy.
7. `Run` implements `balance <file>`, printing one `account amount` line per rolled-up account, sorted by account, and `add <file> <date> <account> <amount> [memo words...]`, which appends and prints nothing. Exit code 0 on success, 1 on a file or entry error (message on stderr), 2 on a wrong command or argument count (usage on stderr).

Write your own tests in `ledger_test.go`, add a short `README.md`, and make `go test ./...` and `go vet ./...` pass. If you have an advisor tool, consult it before you finish.

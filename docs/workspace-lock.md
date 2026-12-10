# Workspace lock: shared rules for several repositories

A project can span several repositories. Each repository keeps its own constitution (`sdd/constitution.md`). To bind them all to one set of shared rules, a repository lists a **workspace lock**: a Markdown file inside the repository that holds the shared rules. qrtx reads it like any constitution file, and it never needs the network, a hub or a licence to do so.

## Turn it on

In `.sdd.yaml`:

```yaml
workspace:
  name: acme                                  # prefix of the shared rules; default W
  lock: sdd/workspace-constitution.lock.md    # default
  max_age: 720h                               # when a lock with a header counts as stale; default 30 days
```

`name` may hold letters, digits, underscore and hyphen. `lock` must be a path inside the repository, and it must not also be listed under `constitution:`. Every key is optional, so `workspace: {}` turns the feature on with the defaults.

## The lock file

A Markdown file with one rule per `##` heading, the same as any constitution file. You can write and copy it by hand. A tool that manages the shared rules for a team may write it for you, with a header on the first line:

```markdown
<!-- qrtx-workspace-lock: name=acme hub=github.com/acme/hub commit=abc123 sha256=<hex> fetched=2026-12-09T10:00:00Z -->
# Shared rules

## Rule 1: No secrets in plans
```

- `sha256` is the SHA-256, in hex, of everything after the header line.
- `fetched` is an RFC 3339 time.
- A file with no header is a hand-kept lock. qrtx loads it and never warns about it.

## How plans cite the shared rules

The shared rules are listed after the repository's own, each with the workspace name in front: `acme/Rule 1: No secrets in plans`. A plan's `## Constitution` line cites a shared rule as `acme/Rule 1` and a repository rule as `Rule 1`, so a "Rule 1" in both files cannot be confused:

```markdown
## Constitution

- C1 acme/Rule 1 → the plan adds no credential
- C2 Rule 1 → V1.1 fails before the fix
```

## What happens when the lock is wrong

| State | `finish-propose` | `change new`, `constitution show`, `change propose-context`, `change review-packet` |
|---|---|---|
| Lock file missing, or present but unreadable (a directory, or a link that leaves the repository) | fails, naming the lock path | print a `warning:` and carry on |
| Header present, body edited after the hash was written | passes with a `warning:` | `constitution show` and the others print the same `warning:` |
| Header present, `fetched` older than `max_age` | passes with a `warning:` | same |
| No header | passes, no warning | no warning |

A repository without a `workspace:` block behaves as it always did.

`constitution propose` refuses a title that matches a shared rule. `constitution accept` writes only to the repository's own constitution file and never touches the lock.

## Versions

The `workspace:` key needs a qrtx release that includes this feature. Older releases ignore the key without an error, and then check plans against the repository's own rules only. Pin the minimum release in your team's setup notes.

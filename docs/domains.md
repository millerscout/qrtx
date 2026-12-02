# Domains

A domain is an area of the project. `sdd/domains.yaml` lists them, each change names at most one, and on a backend with parent support each domain is a parent issue whose subtasks are its issues (their phase subtasks sit below them).

## The file

```yaml
domains:
  - id: tracker          # lowercase kebab-case slug, unique
    title: Tracker       # the title of the parent issue
    paths: [tracker, cli/tracker.go]   # optional: files and directories it covers
    match: [kaneo, jira] # optional: words that put an issue in it
```

A repeated id, a bad slug or an unknown key fails the commands that read the file, naming the line. A project without the file behaves as before.

## Commands

- `qrtx domain propose [--write]` prints candidate domains from the top-level code directories, the package contracts, and the bracketed tags (`[Tag]`) and labels of open issues, with the evidence and the number of issues for each. It calls no model. `--write` creates the file when none exists and never overwrites one. Edit the result: merge repeats, rename titles, add `paths` and `match`.
- `qrtx tracker domain <ref> <id>` makes the issue a subtask of the domain's parent issue, creating that issue once. The parent is found again by role, repository and domain id, so a tracker copy does not make a second one. It does nothing for an issue already under that domain's parent, refuses an issue under any other parent, and refuses a backend without parent support (`unsupported`, nothing created).
- `qrtx domain apply [--yes]` lists, for each open issue without a parent (and not a domain parent or a phase subtask), the one domain whose `match` words appear in its title or equal one of its labels, ignoring case, and names the issues that match none or several. It writes only with `--yes`, leaves an issue that has a parent alone, reports failures and continues, and is safe to run again.

## In a change

A change's domain is its manifest `domain:` field, else the single domain whose `paths` cover the files its request or Observed names. `propose-context` shows it as `domain_id`; its `domain` line stays the directory. An id the file does not list fails `finish-propose` and only warns in `change verify`, `finish-apply` and `archive`. `qrtx tracker start` adds the domain to a new change's manifest when the issue sits under a domain parent.

## Undo

Delete `sdd/domains.yaml` and clear parents with `qrtx tracker parent <ref> --none`. Until the domain parents are archived they stay out of `tracker list` and cannot be started. qrtx deletes nothing.

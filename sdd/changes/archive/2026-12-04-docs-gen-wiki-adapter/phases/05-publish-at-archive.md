# Phase publish at archive

- [x] 5.1 Add the docs queue in `docs_queue.go` (`docs-queue/<slug>.json` in `trackerStateDir`, one entry per archived change, written atomically) and `qrtx docs publish --retry`, which sends each entry and removes it only after the wiki accepts it; an unavailable wiki leaves it queued. Files: `docs_queue.go`, `docs_state.go`.

  verify: `go test . -run TestDocsQueue` covers an unavailable wiki (entry kept), a success (entry removed) and a second run (no change). covers S12
{: id="phase-05-task-1"}
- [x] 5.2 Call the queue from the archive command in `cli/` after `ArchiveChange` has moved the change (leave `ArchiveChange` and the tracker outbox alone): queue, try one publish, tick the change's `## Wiki` task in the archived manifest if present and unticked (best-effort), and on a queue or publish failure print the retry command and exit 0; when the tick cannot be written, print a warning naming the file and exit 0. Files: `cli/cli.go`, `cli/docs.go`.

  verify: `go test ./cli/ -run TestArchivePublish` archives with an unreachable wiki, with an unwritable queue and with no `## Wiki` section, and with an unwritable manifest, checks the change is in `archive/` each time, then runs `publish --retry` and checks one page version and one tick. covers S11,S12,S19,S20,S22
{: id="phase-05-task-2"}
- [x] 5.3 Add `qrtx docs status`: last generation time, published page versions, queued publishes, Go packages with a contract out of all Go packages, and scenarios with no mapped component, kept in a state file so no generated output carries a time. Files: `cli/docs.go`.

  verify: `go test ./cli/ -run TestDocsStatus` checks the output before and after a failed publish and for a repository where only some packages have contracts. covers S13
{: id="phase-05-task-3"}
- [x] 5.4 Add the CHANGELOG entry. Files: `CHANGELOG.md`. The archive itself (`/sdd-archive docs-gen-wiki-adapter`) runs on the implementing branch after `finish-apply` exits 0, as step 7 of `sdd-apply`, because archive refuses a change with an unticked task.

  verify: `grep -n "docs-gen-wiki-adapter" CHANGELOG.md` finds the entry.
{: id="phase-05-task-4"}

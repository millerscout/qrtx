# Phase workflow and docs

- [x] 2.1 Write `.github/workflows/release-tag.yml`: trigger `workflow_run` of `ci` on `main` plus `workflow_dispatch` with a `sha` input; the job runs only when the run concluded `success`, was a `push` and ran on `main`, checks out `head_sha` (or the dispatch `sha`) with full history and tags, runs `scripts/release-tag.sh --dry-run`, on a dispatch asks `gh run list --workflow ci --commit <sha>` for a success when a version would be tagged, runs the script for real, then pushes the tag; `permissions: contents: write` on this workflow only. verify: `grep -n 'contents:' .github/workflows/*.yml` and `grep -n "conclusion == 'success'\|event == 'push'" .github/workflows/release-tag.yml`. covers S5,S8,S13
{: id="phase-02-task-1"}
- [x] 2.2 Add a Releasing section to `CONTRIBUTING.md`: the dating PR, the tag the workflow makes after `ci` succeeds, and the manual run for a missed one. verify: `grep -n -i 'release-tag\|dating' CONTRIBUTING.md`. covers S10
{: id="phase-02-task-2"}
- [x] 2.3 After merge, run the workflow by hand with the v0.10.0 sha and read the log. verify: manual, the run reports that `v0.10.0` exists. covers S9
{: id="phase-02-task-3"}

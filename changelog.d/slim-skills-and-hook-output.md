### Changed

- The `sdd-propose` and `sdd-apply` skills are smaller: the text that only a project with `handoff_in_app: true` or Orca workers needs moved to each skill's `references/handoff.md`, which the skill reads when that applies. `qrtx install`, `update`, `setup` and `skills refresh` write, check and refresh these files too and keep one you edited.
- `qrtx skills list` prints a state after each skill name (`ok`, `missing`, `stale`, `edited` or `linked`).
- New option `apply_builder_model` (`sonnet`, `opus`, `haiku` or `inherit`, default `sonnet`): the model `/sdd-apply` starts the builder agent on. Until now the builder ran on the session's model; `inherit` keeps that.

# Phase component suggestions and docs

- [x] 3.1 For each unmapped scenario in `bddViewOf`'s view (collecting the scenarios in `docs_bdd.go`), ask for a component, accept only an existing package directory, and list a `Suggested component (LLM)` line per scenario in the `bdd-<slug>-prose` chunk; never change the generated chunk or add a flow step. covers S7,S8. verify: `go test . -run LLMSuggest`
- [x] 3.2 Document `docs.llm.command`, the request and reply JSON, the privacy note and `--no-llm` in `docs/config.md`; add a `CHANGELOG.md` entry under Unreleased. covers S9. verify: `grep -n "docs.llm.command" docs/config.md`
- [x] 3.3 Archive the change in this PR with `qrtx change archive wiki-llm-enrich --run-validate`. verify: `qrtx change status --change wiki-llm-enrich`

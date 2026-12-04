# Phase prose chunks

- [ ] 2.1 Add `DocsOutput.Prose` and have `PublishDocs` apply `ReplaceChunk` for it in the same page write, so `architecture-prose` sits beside the generated chunk and the queue and pull-request paths carry it. covers S2. verify: `go test . -run LLMProse`
- [ ] 2.2 In `GenerateDocsWith`, call the command once per view with its spec JSON and add the prose chunk; add `docs gen --no-llm` in `cli/docs.go` with its `docsUsage` line, and leave `WriteDocsHTML` alone. covers S1,S2,S10,S11. verify: `go test . -run LLM`

# Phase wiki contract and fs engine

- [x] 1.1 Add the `wiki@v1` contract and schemas under `docs/schema/wiki/v1/` and `docs/wiki-protocol.md`: ops `get_page`, `put_page` (base version required), `list_pages`, `put_asset`, `get_asset`; assets carry bytes (base64) and a media type. Files: `wiki/wiki.go`, `docs/schema/wiki/v1/request.json`, `docs/schema/wiki/v1/response.json`, `docs/wiki-protocol.md`.

  verify: `go test ./providers/kit/ -run TestWikiSchema` validates sample requests and responses against the schemas. covers S2
{: id="phase-01-task-1"}
- [x] 1.2 Add a `wiki` kind to the kit's `Serve` dispatch (`WikiHandler`), leaving the `tracker` kind unchanged. Files: `providers/kit/wiki.go`.

  verify: `go test ./providers/kit/ -run 'TestWikiKind|TestServe'` shows a wrong-kind envelope returns `invalid` both ways and the tracker tests still pass. covers S1
{: id="phase-01-task-2"}
- [x] 1.3 Add the `fs` engine in `wiki/fs`: one file per page and asset under the wiki root, a version per file, temp file plus rename for atomic writes, and a stale base version returns a conflict naming the current version. Files: `wiki/fs/fs.go`.

  verify: `go test ./wiki/fs/ -run 'TestWikiConflict|TestWikiAtomic'` runs two writers on one base version and kills a write midway. covers S3,S4
{: id="phase-01-task-3"}
- [x] 1.4 Add SVG validation on `put_asset`: reject `<script>`, `on*` attributes, `foreignObject` and `href`/`xlink:href` to another host, naming the construct. Also reject CSS `url(...)`, `image-set(...)` and `@import` to another host in any attribute or `<style>` text (after CSS escapes are decoded), the `set`, `animate*`, `handler` and `listener` elements (animation can set `href` or an `on*` handler later), and any processing instruction other than the xml declaration. Files: `wiki/svg.go`.

  verify: `go test ./wiki/... -run TestWikiSVG` covers one clean and six unsafe files, and an SVG read back byte-identical. covers S2,S7
{: id="phase-01-task-4"}
- [x] 1.5 Add the `qrtx-wiki-http` command in `cmd/` that serves the contract over HTTP for a remote engine, with asset responses sent as `Content-Security-Policy: sandbox` and `X-Content-Type-Options: nosniff`, plus a `docs:` block in the project config (`wiki.driver`, `wiki.root`) documented in `docs/config.md`. Files: `cmd/qrtx-wiki-http/main.go`, `repoconfig.go`, `docs_config.go`, `docs/config.md`.

  verify: `go build ./cmd/... && go test . -run TestDocsConfig` parses the block and rejects an unknown driver, and `go test ./cmd/qrtx-wiki-http/ -run TestAssetHeaders` checks the two headers. covers S1,S21
{: id="phase-01-task-5"}

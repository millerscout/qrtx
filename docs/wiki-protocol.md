# Wiki protocol (`sdd.adapter/v1`, kind `wiki`, contract `wiki@v1`)

`qrtx docs` publishes generated pages and diagrams to a wiki. The wiki can be the built-in `fs` engine, or any program that implements this contract. It reuses the plugin envelope of the [tracker protocol](tracker-protocol.md): one JSON request, one JSON response. The JSON Schemas in [`schema/wiki/v1/`](schema/wiki/v1/) are the machine-readable form.

The protocol is **unstable until qrtx v1**.

## Choosing a wiki

```yaml
# .sdd.yaml
docs:
  wiki:
    driver: fs        # fs (default, built in), or a plugin: s3, gcs, github
    root: docs/wiki   # relative to the repository root
    mode: direct      # direct (default) or pr: see docs/config.md
    base: main        # pr mode only; default is the branch origin/HEAD names
```

## Object-store plugins

`driver: s3` and `driver: gcs` run `qrtx-wiki-s3` and `qrtx-wiki-gcs`, one process per op, found next to `qrtx` and then on PATH. Install one with `qrtx plugin install wiki-s3` (or `wiki-gcs`; see [plugins.md](plugins.md)), or by hand with `go install github.com/millerscout/qrtx/src/qrtx-wiki-s3@latest`. Any other name `x` runs `qrtx-wiki-x`, so a third party can serve the contract. Settings go under `docs.wiki.config` (never a secret) and `docs.wiki.timeout`.

```yaml
docs:
  wiki:
    driver: s3
    config:
      bucket: my-wiki       # required
      prefix: qrtx/         # optional key prefix; objects are <prefix>pages/<path> and <prefix>assets/<path>
      region: eu-west-1     # s3 only; else the AWS config chain
      endpoint: http://localhost:9000   # s3: an S3-compatible store; gcs: a storage emulator
      path_style: true      # s3 only
```

- **Credentials** come from the SDK's default chain: the AWS shared config, environment and roles for S3; application default credentials for GCS. An unknown config key, such as `secret`, is refused by name.
- **Versions** are the store's own: the S3 ETag (assets are one `PutObject`, never multipart) and the GCS generation. A create sends `If-None-Match: *` (S3) or `DoesNotExist` (GCS), an update `If-Match` or `GenerationMatch`, so the store refuses a stale write: `conflict`, with the current version read after the failure.
- **Stores** must honour S3 conditional writes: AWS S3 and MinIO do; check an S3-compatible store before relying on it.
- `docs.wiki.mode: pr` needs `driver: fs`.

## GitHub Wiki plugin

`driver: github` runs `qrtx-wiki-github` (`qrtx plugin install wiki-github`) and publishes to a repository's own GitHub Wiki. A GitHub Wiki has no API; it is the git repository `<repo>.wiki.git`, so the plugin keeps a cached clone (in the user cache directory), commits each write and pushes.

```yaml
docs:
  wiki:
    driver: github
    config:
      repo: owner/name     # required unless remote is set; remote is git@github.com:owner/name.wiki.git
      remote: <url>        # optional: https, GitHub Enterprise, or a local bare repository
      branch: master       # optional; default is the clone's branch
```

- **Credentials** are your own git setup: the ssh agent for the default ssh remote, or a credential helper for an https `remote`. qrtx passes `SSH_AUTH_SOCK` and `GIT_*` to the plugin, not tokens. A `remote` with a password, or any key such as `token`, is refused by name.
- **Layout:** a page `generated/architecture.md` is the file of that name, so it shows in the GitHub Wiki; an asset is `assets/<path>`. A page path may not start with `assets/`. Generated pages link each other and their images from the wiki root (`generated/x.md`, `assets/...`), so the layout is not movable into a subdirectory. Hand-written pages, `Home.md`, `_Sidebar.md` and `_Footer.md` are never changed by a publish. `list_pages` returns every `.md` file with a valid path, so a hand-written page such as `Home.md` is listed; `_Sidebar.md` and `_Footer.md` are skipped, because a leading `_` is not a valid path segment.
- **Page links:** GitHub serves `generated/architecture.md` at `/wiki/architecture`, so a link to `generated/<name>.md#anchor` would open the raw file. The plugin stores such links as `<name>#anchor` and restores the `generated/` form when a page is read, so qrtx sees what it wrote. Page names must be unique across folders. Images (`assets/...` SVG) and Mermaid blocks render as written.
- **Versions** are the git blob id of the file. A write is committed and pushed fast-forward only: when the remote moved, the plugin fetches, and returns `conflict` naming the current version if the file changed, or retries if only other files did.
- **First page:** GitHub creates the wiki repository when its first page is made, so a wiki with no page gives `unavailable` until someone creates one in the web UI.
- **One commit per page and asset** is written, so a large publish makes a long wiki history.
- `docs.wiki.mode: pr` needs `driver: fs`.

## Ops

| Op | Args | Result |
|---|---|---|
| `get_page` | `{path}` | `{path, body, version}` |
| `put_page` | `{path, body, base_version}` | `{path, body, version}` |
| `list_pages` | `{prefix?}` | `[{path, version}]` |
| `get_asset` | `{path}` | `{path, media_type, data (base64), version}` |
| `put_asset` | `{path, media_type?, data (base64), base_version}` | `{path, media_type, data, version}` |
| `list_assets` | `{prefix?}` | `[{path, version}]` |

- **Paths** are relative, slash separated, with no `.` or `..` segment; each segment starts with a letter or digit.
- **Versions** change whenever the content does. A write with `base_version` `""` creates the file and fails with `conflict` when it exists; any other value must equal the current version, or the write fails with `conflict` and the message names the current version.
- **Media type** of an asset comes from its extension (`.svg` is `image/svg+xml`, `.drawio` is `application/vnd.jgraph.mxfile`). A `media_type` that disagrees is `invalid`.
- **Errors** use the tracker codes (`not_found`, `invalid`, `unavailable`, …) plus `conflict`.

## SVG

An asset that ends in `.svg` is checked on `put_asset` and refused, naming the construct, when it has a `<script>` element, an `on*` attribute, a `<foreignObject>`, a link (`href`) that is not a `#fragment`, or CSS `url(...)` or `@import` with a target that is not a `#fragment`. The namespace declaration `xmlns="http://www.w3.org/2000/svg"` is not a link. qrtx does not strip constructs: a changed diagram would be a surprise.

## The built-in `fs` engine

One file per page under `<root>/pages/` and per asset under `<root>/assets/`. A version is the first 8 bytes of the SHA-256 of the content, in hex. A write goes to a temp file in the same directory and is renamed over the target, so a reader sees the old or the new content, never a part. A lock file per target serialises the check of `base_version` and the rename; a lock older than 30 seconds is taken as left by a dead writer.

## `qrtx-wiki-http`

```bash
qrtx-wiki-http --root docs/wiki --addr 127.0.0.1:8787
```

`POST /rpc` takes the request envelope. `GET /asset/<path>` returns the bytes with `Content-Type` from the extension, `Content-Security-Policy: sandbox` and `X-Content-Type-Options: nosniff`, so a browser that opens an SVG does not run script from it. It stores and serves bytes; it is not a viewer, and it has no authentication, so bind it to localhost or put it behind a proxy that has.

## Generated chunks

`qrtx docs gen` writes only between `<!-- qrtx:begin <id> -->` and `<!-- qrtx:end <id> -->`. Text outside a marker pair belongs to the author and is never changed. A page with a begin marker and no end marker is refused whole.

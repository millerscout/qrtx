# Wiki protocol (`sdd.adapter/v1`, kind `wiki`, contract `wiki@v1`)

`qrtx docs` publishes generated pages and diagrams to a wiki. The wiki can be the built-in `fs` engine, or any program that implements this contract. It reuses the plugin envelope of the [tracker protocol](tracker-protocol.md): one JSON request, one JSON response. The JSON Schemas in [`schema/wiki/v1/`](schema/wiki/v1/) are the machine-readable form.

The protocol is **unstable until qrtx v1**.

## Choosing a wiki

```yaml
# .sdd.yaml
docs:
  wiki:
    driver: fs        # fs (default, built in)
    root: docs/wiki   # relative to the repository root
    mode: direct      # direct (default) or pr: see docs/config.md
    base: main        # pr mode only; default is the branch origin/HEAD names
```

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
- **Media type** of an asset comes from its extension (`.svg` is `image/svg+xml`). A `media_type` that disagrees is `invalid`.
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

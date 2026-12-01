```change
name: tally
status: planning
packages: []
```

## Why

A small package reads and writes lists of `name=count` lines, and its two functions are stubs.

## User request

Make `Parse` and `Format` in `tally.go` do what their comments say.

## Acceptance

- `Parse` and `Format` match their comments, and `go test ./...` passes.

## Requirements

- Q1 `Parse` SHALL read `name=count` lines into a map and refuse a bad line.
- Q2 `Format` SHALL write a map as `name=count` lines ordered by name.

## Scenarios

- S1 (Q1) WHEN the text holds `apples=3`, a blank line and `apples=2` THEN `Parse` returns apples as 5, and WHEN a line has no `=` or a negative count THEN it returns an error.
- S2 (Q2) WHEN `Format` gets a map THEN each line is `name=count` ordered by name and ends in a newline, and a nil map gives the empty string.

## Decisions

- D1 Two phases, one function each, each checked by its own visible test. Rejected: one phase for both because the routing step is measured per phase.

## Risks

Deploy: n/a (a test fixture).

Rollback: n/a (a test fixture).

## Tasks

### Phase parse
{: id="phase-01" status="accepted" file="phases/01-parse.md"}

### Phase format
{: id="phase-02" status="accepted" file="phases/02-format.md"}

## Validate

- [ ] V1.1 `go test ./...` covers S1,S2

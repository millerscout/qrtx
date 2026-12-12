### Added

- **Gap check recorded in the plan** (change `propose-gap-check`): after the first `qrtx change finish-propose`, the propose skill has the agent write a `## Gaps` section (`- G1 <section> <finding> → applied|deferred|none`, or `- None: <what was checked>`). `finish-propose` checks that format and prints `gap check not recorded` for a plan without the section (not for the simple band); plans without it still pass.

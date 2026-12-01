# Phase Kaneo relations

- [ ] 1.1 Extend `providers/kaneo/fakeapi` with the task relation routes, including the 409 rule and cross-project filtering, and workspace labels. verify: `go test ./providers/kaneo/fakeapi/ -count=1`.
{: id="phase-01-task-1"}
- [ ] 1.2 Read, add and remove links through relations in `providers/kaneo` (Q1 to Q5), declare `native_links` in `tracker.TrackerCaps` and the capability schema, and trim trailing spaces on read (Q9). verify: `go test ./providers/kaneo/ -count=1`. covers S1,S2,S3,S4,S5,S9
{: id="phase-01-task-2"}

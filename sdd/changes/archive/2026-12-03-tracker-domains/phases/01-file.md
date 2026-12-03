# Phase domains file and propose

- [x] 1.1 Read and validate `sdd/domains.yaml`, add the manifest `domain` field, and show `domain_id` in `propose-context`. verify: `go test . -run Domain -count=1`. covers S1,S3,S8
{: id="phase-01-task-1"}
- [x] 1.2 Add `qrtx domain propose [--write]`. verify: `go test . ./cli/ -run DomainPropose -count=1`. covers S2
{: id="phase-01-task-2"}

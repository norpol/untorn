# How far the collector check reaches

The second round added eleven published fixes from eleven Go repositories. Untorn distinguished the BCC Media fix. The other ten cases returned **inconclusive** on both revisions.

| Set | Projects | Collector pairs | Unguarded to guarded | Inconclusive on both |
| --- | ---: | ---: | ---: | ---: |
| Initial | 3 | 6 | 6 | 0 |
| Additional | 11 | 11 | 1 | 10 |
| Combined | 14 | 17 | 7 | 10 |

Each pair is one named collection site checked in the direct parent and the published fix. The cases were selected from public fixes for concurrent collection. They include tests as well as application code. They do not measure performance on a random sample of programs.

## Where the check succeeded

The [seven before-and-after comparisons](history.md) use source files and compiler listings from both revisions. For BCC Media, the compiler still writes only length on the in-capacity path after the fix. The mutex around the append changes the result. Across the seven pairs, six support the conditional size example under the chosen budgets. No test measured an invalid slice header.

## Where the check stopped

The following cases failed the source contract before Untorn requested an assembly listing. Each one returned exit 2 on both files. This is a coverage gap, and a passing guard check would have been misleading.

| Published fix | Function | Variable or field | Reason |
| --- | --- | --- | --- |
| [ycombinator/usta-norcal-club-newsletter](https://github.com/ycombinator/usta-norcal-club-newsletter/commit/29849822dd3cf83046262bbecc7eb5e6d1e4cc49) | `LoadTeams` | `Teams` | The slice belongs to a receiver. |
| [Vishwas-hub/airom](https://github.com/Vishwas-hub/airom/commit/88756646b3a0cf07de5c19189c407b801327074f) | `walkPaths` | `got` | A directory walker invokes the callback. |
| [fluxcd/flux-mirror](https://github.com/fluxcd/flux-mirror/commit/60257b5ea896df4c5776ed6b9687abae3c8da3c7) | `TestRunner_EntriesAreSequential` | `order` | The job is stored in a struct and invoked by a runner. |
| [seaweedfs/seaweed-up](https://github.com/seaweedfs/seaweed-up/commit/bdaa0042a799995e51b04937cc316f1db1abd3fe) | `DeployCluster` | `deployErrors` | Two different worker blocks append errors. |
| [lightninglabs/taproot-assets](https://github.com/lightninglabs/taproot-assets/commit/94a3c1e78df6208e6a856b87e502027ccf6e9ffd) | `syncRoot` | `newLeafProofs` | The slice is preallocated with `make`. |
| [getsynq/dwhsupport](https://github.com/getsynq/dwhsupport/commit/c6eb4bdf52bf68ab87c8e1c351151a77398f23ef) | `querySqlDefinitionsApi` | `rows` | The collector has two append statements. |
| [mark3labs/kit](https://github.com/mark3labs/kit/commit/d44b131658a47e12b45a83083c5e8169191466c0) | `runStreaming` | `chunks` | The result slice is declared inside a goroutine. |
| [CptPakundo/MPRP](https://github.com/CptPakundo/MPRP/commit/73d237d01c85bd5ce4c2a685a2a13d2228aa42d6) | `TestReplayLookups` | `logs` | The result slice is declared inside a test callback. |
| [eirueimi/unified-cd](https://github.com/eirueimi/unified-cd/commit/9b3893dbf399a9593fb88555a10e6a4a1d08bcde) | `executeRun` | `hookStack` | The hook element type is outside the calibrated set. |
| [mrz1836/sigil](https://github.com/mrz1836/sigil/commit/c0af2d16afa5c81bf2510e450f73d6883e2e0d61) | `FetchBalances` | `Results` | The slice is a field of a batch result. |

[The fixture manifest](coverage.json) records the source path, parent, fix, checksums and actual diagnostic for each pair. The source checks used the default flags with only the function and slice specified. No helper rewrote these files.

## Independent tests of published fixes

The Go race detector supplied a useful cross-check for the two callback cases. All commands used Linux amd64, Go 1.27.5 and `GOMAXPROCS=4`. Race detection is sensitive to scheduling.

| Upstream test | Parent | Fix |
| --- | --- | --- |
| Flux Mirror · `TestRunner_EntriesAreSequential` | Race in the job callback at runner_test.go line 250 | Passed |
| AIROM · `TestLocalPathDelegation` | Single runs varied. Both ten-run batches reported a race in gitsource_test.go at line 20. | Single run and ten-run batch passed |
| [gokrazy/tools · TestStreamLogConcurrentCancel](https://github.com/gokrazy/tools/commit/ef964f3028c4ee366fd3c353e873c6148783c8fc) | Race on a shared HTTP client | Passed |

The third comparison exercises a separate, documented log-stream issue. It uses the fix's test file on the parent through a Go overlay. It involves no collector contract and is excluded from all counts above.

## Repeat the checks

From the repository root, run the following commands with Python 3, Git and Go on Linux amd64. The first command downloads pinned files and validates their SHA-256 digests. The second runs the existing whole-package comparison for BCC Media.

```sh
python3 tools/coverage_replay.py
python3 tools/history.py --project bcc > /tmp/untorn-bcc.json
```

The first command verifies the recorded limitations against the current checker. An unexpected verdict or a missing file fails the replay. A successful replay means the diagnostics matched. The ten cases remain inconclusive.

To execute the three upstream tests separately, use `python3 tools/upstream_regressions.py`. This step requires a C compiler and a local loopback listener for the gokrazy test. It fetches the exact commit pairs and runs only the named tests using `go test -race`. Compare the printed results on both revisions. A parent can pass if the race does not occur during that run.

## Untorn compatibility

The compiler probe, `go test -count=1 ./...`, `go vet ./...` and `go test -race -count=1 ./...` passed on Go 1.25.5, 1.26.12 and 1.27.5. Those checks use Untorn's own fixtures. All three compiler probes reported L for reslicing, LC for replacement, L for an in-capacity append and CL for a growing append.

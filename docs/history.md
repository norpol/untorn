# Seven collector regressions in four Go projects

These examples come from ordinary bug fixes with public commit histories. The input to Untorn is the same function and result variable on both sides. The checker reads the original Go file and compiler output for the whole package. It receives no revision ID, expected verdict or patch text. The replay driver checks the verdict afterward.

## Static comparison

Each link goes to the exact line in the original repository. The compiler emits the same two size-store patterns at all fourteen source locations. An in-capacity append writes length, and a growing append writes capacity followed by length. The change in each patch is a mutex shared across workers.

| Project and result | Parent, unguarded | Fix, guarded | Shared mutex | Conditional size example on parent |
| --- | --- | --- | --- | --- |
| parallel · `Execute.errs` | [25](https://github.com/Pushwoosh/parallel/blob/ef556d233ed97eae1efc1c0d11dda73b8c5158c5/execute.go#L25) | [27](https://github.com/Pushwoosh/parallel/blob/57a5c4b2e9f305f9e1b4ca50c8e7c80360082b18/execute.go#L27) | `errsMu` | 1 change, 2 restored |
| parallel · `ExecuteOpts.errs` | [58](https://github.com/Pushwoosh/parallel/blob/ef556d233ed97eae1efc1c0d11dda73b8c5158c5/execute.go#L58) | [63](https://github.com/Pushwoosh/parallel/blob/57a5c4b2e9f305f9e1b4ca50c8e7c80360082b18/execute.go#L63) | `errsMu` | 1 change, 2 restored |
| github-exporter · `getRepoMetrics.data` | [169](https://github.com/githubexporter/github-exporter/blob/156a1595ee07312e8f8b39a1422234d9ee2174d3/exporter/prometheus.go#L169) | [174](https://github.com/githubexporter/github-exporter/blob/8356ea9dbcb79633083f1c6a810cf192c7a75bc8/exporter/prometheus.go#L174) | `mu` | 1 change, 2 restored |
| github-exporter · `getUserMetrics.data` | [203](https://github.com/githubexporter/github-exporter/blob/156a1595ee07312e8f8b39a1422234d9ee2174d3/exporter/prometheus.go#L203) | [213](https://github.com/githubexporter/github-exporter/blob/8356ea9dbcb79633083f1c6a810cf192c7a75bc8/exporter/prometheus.go#L213) | `mu` | 1 change, 2 restored |
| github-exporter · `getOrgMetrics.data` | [242](https://github.com/githubexporter/github-exporter/blob/156a1595ee07312e8f8b39a1422234d9ee2174d3/exporter/prometheus.go#L242) | [257](https://github.com/githubexporter/github-exporter/blob/8356ea9dbcb79633083f1c6a810cf192c7a75bc8/exporter/prometheus.go#L257) | `mu` | 1 change, 2 restored |
| BCC Media · `copyObjects.copyErrors` | [67](https://github.com/bcc-code/bcc-media-platform/blob/be7f72a845d3de3764d19ad400f71d7dea93d94d/backend/asset/copy-objects.go#L67) | [72](https://github.com/bcc-code/bcc-media-platform/blob/5674a9874398fba1f990dd9c4679669d804a1d3b/backend/asset/copy-objects.go#L72) | `copyErrorsMu` | 1 change, 2 restored |
| TSGolint · `RunLinterOnProgram.flatQueue` | [207](https://github.com/oxc-project/tsgolint/blob/6a2d58ac52808d0c9f863e8e024eae2f4b600e76/internal/linter/linter.go#L207) | [210](https://github.com/oxc-project/tsgolint/blob/103630501943cc845885844b3bf09241ee73a1ea/internal/linter/linter.go#L210) | `flatQueueMu` | None for 4 appends |

The six positive examples share one arithmetic case. For a budget of five appends, a pending growth and an in-capacity append from different valid prefixes can project to (length 4, capacity 1) in the model. The observed loss of a result can also occur with two proposals from the **same** prefix and a valid final size. An invalid pair is a conditional calculation, never a measurement from these tests. See [model assumptions](model.md).

[Raw reports](history.json) contain the source hashes, toolchains, locations, compiler offsets, capacities and minimum counts. These seven cases were selected from known fixes. [Ten more cases](coverage.md) returned inconclusive and are reported separately. These figures cannot estimate precision or recall on other projects.

## What actually ran

[Selected lines from both runs](upstream-tests.txt) preserve the race warnings, counts and outcomes. The upstream tests added by the first two fixes ran under `go test -race -count=1` with `GOMAXPROCS=4`. For each parent, a Go overlay supplies just the new test file. Production source is unchanged. The fixed revision uses its own copy of the same test. These are separate instrumented builds from the uninstrumented compiler listings.

| Upstream test | Parent, first run | Parent, clean replay | Fixed in both runs |
| --- | --- | --- | --- |
| parallel · Execute | Race, 735 of 1,000 errors | Race, 698 of 1,000 | Pass, 1,000 |
| parallel · ExecuteOpts | Race, 771 of 1,000 errors | Race, 792 of 1,000 | Pass, 1,000 |
| github-exporter · repositories | Race | Race | Pass, 20 |
| github-exporter · users | Pass | Pass | Pass, 20 |
| github-exporter · organisations | Race, 19 of 20 repositories | Race | Pass, 20 |

The [parallel fix and tests](https://github.com/Pushwoosh/parallel/commit/57a5c4b2e9f305f9e1b4ca50c8e7c80360082b18) cover two error collectors. The [exporter fix and test](https://github.com/githubexporter/github-exporter/commit/8356ea9dbcb79633083f1c6a810cf192c7a75bc8) use a local HTTP server. Its users case has just one configured user, so the outer group starts one worker. That input does not exercise the checker’s multi-user assumption. Race timing and output counts vary across runs.

The [BCC Media fix](https://github.com/bcc-code/bcc-media-platform/commit/5674a9874398fba1f990dd9c4679669d804a1d3b) puts error collection in a shared critical section. We compiled the asset package on both revisions and checked the reported append. This test makes no storage requests and runs no copy jobs.

[TSGolint PR 529](https://github.com/oxc-project/tsgolint/pull/529) describes zero-valued work entries, a nil queue and a deadlock. This comparison is static only. We supplied `-callback ForEachCheckerParallel` from the upstream API and checked the [pinned worker pool](https://github.com/microsoft/typescript-go/blob/2437fa43e85103d2a18e8e41e1a2a994d0708ccf/internal/compiler/checkerpool.go#L25-L43) and [callback dispatch](https://github.com/microsoft/typescript-go/blob/2437fa43e85103d2a18e8e41e1a2a994d0708ccf/internal/compiler/checkerpool.go#L91-L102). The default pool has up to four checkers. With four appends the model still permits a lost result, but the overlap needed for the calibrated skipped-store example requires five. The check does not diagnose the cause of the reported deadlock.

## Reproduce from a clean checkout

Use Linux amd64, Python 3.10+, Git and a Go toolchain supporting version selection. Allow access to GitHub, Go modules and the pinned toolchains. The TypeScript dependency requires several GB of temporary space and cache for its first build.

```sh
python3 tools/history.py > /tmp/untorn-history.json
diff -u docs/history.json /tmp/untorn-history.json
```

This runs only the static comparisons. It fetches the exact commit and parent, checks the parent link and verifies that the analyzed file has no changes. The driver uses Go 1.27.5 for parallel, github-exporter and BCC Media. TSGolint uses Go 1.25.5 because its historical JSON dependency does not compile under 1.27. The driver prepares its pinned TypeScript dependency with the upstream patches. It uses `-trimpath` and records compiler PCs relative to each function. Different toolchains or build flags can change offsets.

To also run the upstream tests, use a C compiler and enable loopback for the exporter's local server.

```sh
python3 tools/history.py --project parallel --project exporter --race > /tmp/collectors.json
```

The driver writes reports to stdout and test logs to stderr. A missed race on the parent, a failed fixed test, a changed verdict or missing compiler evidence fails the replay. The two other cases, BCC Media and TSGolint, have no runtime step. Use `--project parallel` alone for the smallest download.

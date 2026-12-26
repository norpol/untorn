# Untorn

Untorn checks one Go collector at a time. Give it a function and its result slice. It locates the append in a repeated worker, checks for a shared mutex, and reads the package's Go compiler listing to see which size fields each append path writes.

The distinctive question is **how much interleaving does a skipped store save?** Untorn compares the minimum number of changes of writer with the emitted stores and with the omitted stores restored. It keeps missing results and inconsistent size fields separate.

[Historical comparisons](docs/history.md) · [Model and assumptions](docs/model.md) · [Machine-readable results](docs/history.json)

## Try it locally

Use an amd64 Go toolchain. The module uses only the Go standard library. The compiler checks have been exercised on Linux with Go 1.25.5, 1.26.12 and 1.27.5.

```sh
go build -o untorn ./cmd/untorn
./untorn probe
./untorn model 4 3 1 2
./untorn check -func Results -slice results examples/collector/collector.go
```

To install the CLI on your Go path, run `go install github.com/norpol/untorn/cmd/untorn@latest`.

The example collects errors under one mutex shared by all workers. The last command prints the following result.

```text
collector.go:18  Results.results  guarded  [go]
Size stores    with room L    with growth CL
Shared mutex mu covers the selected append. Overlap excluded for this contract.
```

`L` means a length store. `CL` means a capacity store followed by a length store. The checker projects away the data pointer. `probe` compiles a small embedded Go file, so you can test the local compiler independently.

For the arithmetic example, the original capacity is 4. One writer reslices to length 3. The other publishes length 1 and capacity 2. Both proposals are valid. A final pair of (3, 2) needs one change of writer if the first writer skips capacity, or two if both writers store both fields in the same order. See [the calculation](docs/model.md).

## Use a regression contract

```sh
./untorn check -func Execute -slice errs -appends 5 -json /path/to/parallel/execute.go
```

The contract assumes that multiple workers can reach the same append without other serialization. Supply a function and slice you know have this role. A worker limit of one, a channel protocol or an outer lock can invalidate that assumption. The check is local to the selected source file.

By default, `check` runs `go build -buildvcs=false -mod=readonly -gcflags=-S` in the file's directory with `GOPROXY=off`. Use a trusted checkout with the dependencies already available. It never runs the target program. To inspect an archived listing, pass `-asm FILE` from the exact same build. The source position, function, captured variable and machine instructions must match. These checks cannot authenticate a listing.

| Exit | Result | Interpretation |
| --- | --- | --- |
| 0 | `guarded` | One outer `sync.Mutex` protects the selected operation. |
| 1 | `unguarded` | No recognized guard protects this collector. Review the overlap assumption. |
| 2 | `inconclusive` or usage error | Unsupported source, unknown synchronization, missing build evidence or bad arguments. |

`-json` adds source positions, relative compiler offsets, measured sequential capacities and the conditional size calculation when applicable. `-appends` sets a total budget from 2 to 256, default 5. It is an input assumption. With a budget of four, the calibration may still allow a lost result while yielding no skipped-store size example. A guard regression alone determines exit 1.

### Supported shapes

* A directly declared empty local slice, either `var out []T` or `out := []T{}`, with a single assignment `out = append(out, item)` in a worker. The collector can be a function or a method.
* A repeated `go func` or `errgroup.WithContext` group’s `Go` callback inside a loop. For other APIs, `-callback METHOD` explicitly declares that the sole function argument can run concurrently. Untorn checks the call site and records this assumption.
* An outer variable declared as `sync.Mutex`, with adjacent `Lock`, append and `Unlock`, or adjacent `Lock`, deferred `Unlock` and append. Ambiguous lock scopes go to review.
* Elements of type `int`, `string`, `error`, pointers, or locally declared structs of up to four pointer or channel fields. The calibration uses an equivalent element size and pointer class.
* The supported amd64 Go compiler pattern for one-element append. Source bindings are resolved lexically in one file. Unknown compiler shapes are inconclusive.

Untorn does not prove that workers overlap, resolve arbitrary aliases or check other readers and writers. Its size model cannot establish actual memory damage or diagnose which execution occurred. Pair it with focused `go test -race` coverage.

## Check the evidence

```sh
go test ./...
go test -race ./...
go vet ./...
python3 tools/history.py --project parallel --race > parallel.json
```

The first three commands test Untorn locally. The last command downloads a pinned repository and uses the upstream regression test on both revisions. [See the replay guide](docs/history.md) for all four projects and the [coverage report](docs/coverage.md) for additional published fixes that returned inconclusive.

Licensed under [Apache 2.0](LICENSE).

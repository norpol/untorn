# What the skipped store changes

## One observation, two writers

A slice has a data pointer, a length and a capacity. This calculation tracks only the two size fields. Let the initial pair be (0, c). X observes capacity a, checks n ≤ a, and proposes (n, a). Y independently proposes (m, d) with 0 ≤ m ≤ d. The check is a separate event. We observe only the state after both writers have finished.

Compare two decisions. Does X store capacity? Can fields be written separately? This gives four models, all with sequentially consistent, indivisible field events.

| Model | X stores | Y stores | Final length can exceed capacity when |
| --- | --- | --- | --- |
| A | Both together | Both together | Never |
| B | Length | Both together | P |
| C | Length | Both separately | P |
| D | Both separately | Both separately | P or Q for a common order |

P means d < n ≤ c. Q means n ≤ c < m ≤ d. In D with X in length-capacity order and Y in capacity-length order, only Q is possible. Reversing those orders permits only P. The exported [Guarded function](../model/slice.go) gives all eight predictions, with the two versions of C represented by a shared field.

In B and C, Y supplies the final capacity. An invalid pair therefore needs X's length n > d. X could only have passed the check against c. Conversely X can check against c, Y can complete its publication and X can store length. This proves P without requiring any interleaving between the two groups of stores. In D the other invalid combination (m, c) explains Q.

## Minimum for a fixed target

Consider two fixed proposals for any finite number of fields. Both writers have at least one store. Each visits its fields at most once in a common order. Every merge preserving those orders is allowed. A skipped value must equal the corresponding initial value.

1. Reject targets that disagree with a forced value at an untouched, singly written or equal-valued field.
2. Keep the fields where both writers store different values. In common field order, write down the writer whose value the target requires at each retained field.
3. Count runs of identical letters. The minimum number of changes between consecutive stores’ authors is the larger of one and that count.

**Lower bound.** The last stores at retained fields occur in field order. The losing store at the first retained field precedes the first winner. This gives a subsequence with a change into the first run and another at each run boundary. Both writers act even if there are no retained fields.

**Construction.** Start by letting the first losing writer cover the first run. For each run, its winning writer stores that run and continues through the next run, where it must lose. This covers every retained field exactly once per writer. Insert unconstrained stores into their writer’s blocks in field order. With no forced winners, use two uninterrupted blocks.

Restoring skipped values preserves every old reachable target under these assumptions. It can insert extra forced winners into the sequence. Deleting letters cannot increase the number of runs, so omission can reduce the minimum for a shared target. This statement does not extend to different field orders or to constraints between writers.

For `untorn model 4 3 1 2`, in capacity-length order the forced winners are X with omission and YX with restoration. The costs are 1 and 2. The count excludes reads, checks, the earlier prefix and CPU context switches.

## Applying it to a collector

A named collector gives two distinct questions.

* If two appends observe the same length and each adds one, either published length counts just one additional result. This loss can happen even when every final size is valid.
* The skipped-store comparison needs a different observation history. The local calibration starts empty and measures a sequence of capacities using the same element size and pointer class. Y is a pending growth proposal from empty. After a later valid prefix, X is an append that fits within its observed capacity. The model tests P for those fixed proposals. The prefix uses n−1 calls, X and Y use two more, so a budget of at least n+1 is required.

For measured capacities 0, 1, 2, 4, 4, 8 the five-call example has initial size (3, 4), X = (4, 4) and Y = (1, 1). The projected target (4, 1) costs one change with omission and two after restoration. The prefix is a conditional input to the mathematical comparison. The compiler listing establishes a store pattern. It cannot establish that the program realizes the prefix, or that a reported race had this outcome.

A common mutex enclosing the entire append serializes the observations and stores at that site. The same machine instructions can remain while the model's overlapping proposals are excluded.

## Validation and sources

[Independent Go tests](../model/model_test.go) interpret 211,410 nominal schedules over 3,645 inputs with c, n, m and d from 0 to 8. Of those schedules, 85,320 fail the guard and 6,930 finish with length above capacity. The binary-field oracle enumerates 2,572,456 masked store orders through five fields. Of 176,434 reachable (X, Y, target) triples, 55,156 have a smaller minimum with omissions. Counts do not estimate likelihood.

* [Go memory model, implementation restrictions](https://go.dev/ref/mem#restrictions)
* [Internal ABI and slice layout](https://github.com/golang/go/blob/go1.27.5/src/cmd/compile/abi-internal.md#memory-layout)
* [Go compiler reslice assignments](https://github.com/golang/go/blob/go1.27.5/src/cmd/compile/internal/ssagen/ssa.go#L1917-L1948) and [store selection](https://github.com/golang/go/blob/go1.27.5/src/cmd/compile/internal/ssagen/ssa.go#L5662-L5715)
* [Append lowering in the Go compiler](https://github.com/golang/go/blob/go1.27.5/src/cmd/compile/internal/ssagen/ssa.go) and [runtime slice growth](https://github.com/golang/go/blob/go1.27.5/src/runtime/slice.go)

The source and compiler checks are implementation-specific. The proof is about the restricted model. No claim of historical priority is made.

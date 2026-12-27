# WhyML plugin demo

The `whyml` plugin translates annotated Go to [WhyML](https://www.why3.org/)
and can prove the result with Why3. Annotations are parsed by the shared GOSL
front end (`framework/gosl`) and translated from its IR.

```
whyml-demo/
  sort/insertion_sort.go          insertion sort: result sorted + permutation of input
  behaviors/behaviors.go          named behaviors: a partition, a gap and an overlap
  success/control_flow.go         if/switch/for/range, break/continue/labels, \old, multiple results
  success/statement_contracts.go  proved breaks, continues and returns clauses
  success/strings.go              equality, length, concatenation, byte indexing and substrings
  failure/failures.go             bugs and wrong contracts that Why3 must reject
  failure/statement_contracts.go  one incorrect clause for each kind of exit
```

Each `.go` file has its generated WhyML next to it. For example, compare
[strings.go](success/strings.go) with [strings.mlw](success/strings.mlw).
The `.mlw` files are plain Why3 modules and can be
proved without the plugin (or opened in `why3 ide`):

```sh
./tools/dev exec bash -lc 'cd whyml-demo/sort && why3 prove -P cvc5 -t 30 -a split_vc insertion_sort.mlw'
./tools/dev exec bash -lc 'cd whyml-demo/success && why3 prove -P z3 -a split_vc strings.mlw'
```

`TestDemoModulesUpToDate` fails when they no longer match the translator;
regenerate them with the plugin (the default output is next to the source):

```sh
./tools/dev exec bash -lc 'cd framework && for f in ../whyml-demo/{sort,success,behaviors,failure}/*.go; do
    ./build/framework file --plugin whyml "$f" || exit 1
done'
```

## Running

For native Linux setup, see [WhyML and Why3 installation](../whyml/README.md).

The development container has Why3 1.8 with Z3 and CVC5:

```sh
./tools/dev build
./tools/dev exec bash -lc 'cd framework && ./build/framework file --plugin whyml \
    --plugin-config "whyml:output:/tmp/sort.mlw;prove:true" ../whyml-demo/sort/insertion_sort.go'
# [whyml] ...: info: WhyML written to /tmp/sort.mlw
# [whyml] ...: info: why3: 21 of 21 verification conditions proved
```

Unproved goals are reported at their Go source position:

```
[whyml] whyml-demo/failure/failures.go:47:11: error: not proved: ensures euclidean in rem'vc (z3: Timeout, cvc5: Unknown)
```

Options (`--plugin-config whyml:key:value;key:value`):

| key       | default       | meaning                                          |
|-----------|---------------|--------------------------------------------------|
| `output`  | next to input | path of the generated `.mlw` file                |
| `prove`   | `false` for file, `true` for package | run `why3 prove` after translating               |
| `provers` | `z3,cvc5`     | provers; a goal is proved if one of them proves it |
| `timeout` | `10`          | per-goal time limit in seconds                   |
| `why3`    | `why3`        | Why3 executable                                  |

## Finite goroutine protocols

The same plugin can translate closed, statically scheduled protocols with
unbuffered `int` channels. After [initial setup](../whyml/README.md), run from the repository root

```sh
framework/build/framework package -p whyml whyml-demo/goroutines/examples /tmp/protocols
framework/build/framework file -p whyml \
  --plugin-config 'whyml:output:/tmp/finite.mlw;prove:true;provers:z3' \
  whyml-demo/goroutines/examples/finite.go
```

| Key | Meaning |
|-----|---------|
| `entry` | Select one closed concurrent entry and its spawned workers. Omit for whole-file translation. |
| `workers` | Optional explicit list of sibling Go files without specifications. By default the plugin discovers active files of the same package. |
| `core` | Override the discovered library directory. Alternatively set `GPMA_WHYML_CORE`. |
| `diagram` | Add `-c whyml:diagram:true` to emit a Mermaid topology diagram per module (default false). |
| `strict` | Treat skipped entries as errors (default false). |

The package command produces five `.mlw` files by default and reports
three skipped entries requiring manual models. Omit the output directory to
use `whyml-out/` inside the package. A deadlock, failed proof or empty
selection causes a nonzero exit. The file command writes a combined module.
Use `entry`, `workers` and `output` only with the file command.

Try `Simple`, `EchoPair`, `ConsumePair`, `Summer` and `Adder`. The plugin also
accepts new functions in the supported subset. It checks endpoint ownership,
worker startup and matching operation order. The larger stream and recursive
sieve models in `goroutines/models` are handwritten. Run `make -C whyml check`
to check the libraries, manual models and generated examples separately.
See [protocol semantics and limits](../whyml/goroutines/docs/verification.md).

## Annotations

GOSL (ACSL for Go) in `/*@ ... */` comments: `requires`, `ensures` (with
`\result`, `\result_N`, named results and `\old`), `loop invariant`,
`loop variant`, `assert`, and `logic`/`predicate`/`lemma` declarations over
`integer` and `boolean`. Specification integers are mathematical. Built-in
predicates over slices:

| GOSL                         | WhyML (`array.ArrayPermut` / `ArrayExchange`) |
|------------------------------|---------------------------------------------|
| `permutation(a, b)`          | `permut_all a b`                            |
| `permutation_range(a,b,l,u)` | `permut_sub a b l u`                        |
| `exchange(a, b, i, j)`       | `exchange a b i j`                          |

Go code and annotations support string equality (`==`, `!=`), concatenation
(`s + t`), indexing (`s[i]`) and substrings (`s[i:j]`, `s[:j]`, `s[i:]`, `s[:]`).
Use `len(s)` to compare lengths with `==`, `!=`, `<`, `<=`, `>` or `>=`.
Go code also supports `s += t`.

```go
/*@ requires 0 <= n && n <= len(s);
    ensures len(\result) == n; */
func Prefix(s string, n int) string { return s[:n] }
```

### Named behaviors

A behavior applies when all its `assumes` predicates hold at function entry.
Without `assumes` it always applies. Each active behavior contributes its
own `requires` and `ensures` clauses.

```go
/*@
behavior negative:
    assumes x < 0;
    ensures \result == 0;
behavior nonnegative:
    assumes x >= 0;
    ensures \result == x;
complete behaviors;
disjoint behaviors negative, nonnegative;
*/
func clamp(x int) int {
    if x < 0 { return 0 }
    return x
}
```

`complete behaviors` asks Why3 to prove that at least one selected behavior
applies. `disjoint behaviors` asks it to prove that no two selected behaviors
apply together. Both clauses accept a comma-separated list of names and
default to all named behaviors. Only the function's global `requires` restrict
the inputs for these proofs.

Compare the [Go contracts](behaviors/behaviors.go) with the [generated WhyML](behaviors/behaviors.mlw).
Two goals intentionally fail at `x == 0`:

| Function | `complete behaviors` | `disjoint behaviors` |
|----------|----------------------|----------------------|
| `Clamp` | Proved | All three pairs proved |
| `Gap` | Not proved: neither guard holds | Proved |
| `Overlap` | Proved | Not proved: both guards hold |

In `Overlap`, the local `requires x < 0` restricts callers, but it is not a
hypothesis of `overlap_disjoint_2`.

### Statement contracts

Statement contracts support abrupt exits through `breaks`, `continues`,
`returns` and `exits`. Each predicate is checked when the corresponding control transfer
leaves the annotated statement.

In [FirstPositive](success/statement_contracts.go), the loop scans a slice
until it reaches zero or finds a positive value. The contract on the inner
block describes all three exits. The [generated WhyML](success/statement_contracts.mlw)
checks each clause immediately before the corresponding transfer.

| Input | Exit from the block | Condition checked |
|---|---|---|
| `[]int{0}` | `break` stops the scan | `breaks stopped: a[i] == 0;` |
| `[]int{-1}` | `continue` skips the negative value | `continues skipped: a[i] < 0;` |
| `[]int{5}` | `return` gives the index of the positive value | `returns found: \result == i && a[i] > 0;` |

The [failure example](failure/statement_contracts.go) uses the same Go code
with three incorrect clauses. Each input above violates the corresponding
clause, so Why3 should report three unproved goals in the
[generated module](failure/statement_contracts.mlw).

A `break` targeting a loop or switch inside the annotated statement is an
internal exit. A `continues` postcondition is checked before the loop's post
statement executes. The `returns` clause can refer to `\result` and
`\result_N`. In statement postconditions, `\old` refers to the state at
entry to the annotated statement.

Statement contracts also support `requires`, `ensures` and named behaviors
whose `assumes` predicates are evaluated at statement entry. Behavior selectors
(`for`), completeness and disjointness clauses, and other statement contract
clauses are currently unsupported.

### Завершение процесса через `os.Exit`

В последовательном коде `exits P;` требует истинности `P`, если функция
или аннотированный оператор завершает процесс через `os.Exit`. Условие
действует и при выходе из вызванной функции. При обычном возврате проверяется
`ensures` функции, при выходе из оператора по `return` — его `returns`.

```go
package example

import "os"

/*@ ensures n >= 0 && \result == n;
    exits invalid: n < 0 && \exit_status == 2; */
func NonNegative(n int) int {
    if n < 0 {
        os.Exit(2)
    }
    return n
}
```

- `\exit_status` обозначает целочисленный аргумент `os.Exit`, включая ноль.
  Он доступен только в `exits`. В этом условии нельзя использовать
  `\result` или `\old(\exit_status)`.
- Несколько условий действуют одновременно. В `behavior` условие `assumes`
  вычисляется на входе в функцию или оператор. К этому же моменту относится
  `\old`. Клауза `exits \false;` запрещает выход через `os.Exit`.
- Плагин передаёт код исключением WhyML `GoExit int`. Клауза функции
  становится `raises`, а при выходе из оператора проверяются его условия
  и исключение передаётся дальше. Без `exits` вызывающий код не получает
  гарантий о значении статуса. Если вызовов с таким эффектом нет, плагин
  проверяет корректность выражения, а отдельной цели для выхода нет.
- Это расширение последовательной трансляции. Оно не моделирует завершение
  других горутин, переполнение Go или преобразование статуса операционной
  системой. Для `panic` остаётся требование недостижимости.

Из каталога `framework` запустите
`go test -count=1 -v ./gosl/... ./plugin/whyml -run '^TestExit'`.
Для доказательств нужны Why3 и настроенный Z3. См. [отчёт о проверке](../framework/plugin/whyml/reports/verification-report.md).

## Go vs WhyML semantics

The translation keeps the Go semantics where the two languages differ:

- **Evaluation order.** Go evaluates calls (and receive operations) of an
  expression left to right; WhyML does not fix the evaluation order of
  operands. Operands are let-bound left to right when one of them contains a
  call (`f(x) - f(y)`). Go leaves the order of variable reads relative to
  calls unspecified (`a[0] + f(a)`); the plugin warns about such reads.
- **Assignment** is two-phase: in `i, a[i] = 1, 2` the index `i` and the
  right-hand sides are evaluated before any variable is assigned.
  `a[i], a[j] = a[j], a[i]` becomes `swap a i j` (its `exchange` postcondition
  gives the permutation lemmas).
- **`continue`** in a `for` loop runs the post statement (`i++`); WhyML's
  `continue` would skip it, so it is translated to an exception caught at the
  end of the body. **`break`** inside a `switch` leaves the switch, and labeled
  `break`/`continue` refer to outer loops; both are exceptions.
- **`switch`** evaluates the tag once, tries cases top to bottom, runs
  `default` if nothing matches wherever it appears, and does not fall through.
- **Parameters** are mutable variables in Go: assigned parameters are copied
  to local `ref`s; contracts and `\old(p)` refer to the value passed by the
  caller.
- **Named results** start with their zero value; a bare `return` returns them.
- **Run-time panics** are proof obligations: division by zero
  (`mach.int.Int`), out-of-bounds indexing or slicing, and explicit `panic`
  (must be unreachable).
- **Division:** `/` truncates towards zero and `%` has the sign of the dividend
  (`int.ComputerDivision`), unlike Euclidean division.
- **Termination:** a function whose loops all have a `loop variant` must
  terminate. Loops without one, recursion (GOSL has no `decreases` yet), and
  callers of such functions get `diverges`. Range loops get the variant
  `len(x) - i` automatically.
- Slices are mutable references, like Why3 arrays.
- **Strings** are immutable sequences of bytes (`seq.Seq`). `len(s)` counts
  bytes, not Unicode code points. `s[i]` reads one byte (`0 <= i < len(s)`);
  `s[i:j]` excludes the upper bound and may be empty (`0 <= i <= j <= len(s)`).

## Not modelled yet

- **Integer overflow.** All integer types are translated to the unbounded
  WhyML `int`; Go integers wrap around (two's complement), so programs that
  overflow can be proved wrongly. Conversions between integer types are the
  identity. Bit operations and shifts are rejected.
- Lexicographic string comparisons, slicing arrays or slices, `append`,
  capacity, the `nil` literal (a zero-valued slice variable is an empty array),
  floats, maps, structs, pointers, methods, closures, `defer`, general-purpose
  concurrency, and `fallthrough`.
- `assigns`/`loop assigns` (Why3 computes the written locations itself).

Unsupported constructs are reported at their source position. Critical
translation errors prevent writing or proving a partial module. The CLI
returns a nonzero exit status for critical errors or unproved goals.

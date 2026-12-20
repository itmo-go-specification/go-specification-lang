# WhyML plugin demo

The `whyml` plugin translates annotated Go to [WhyML](https://www.why3.org/)
and can prove the result with Why3. Annotations are parsed by the shared GOSL
front end (`framework/gosl`) and translated from its IR.

```
whyml-demo/
  sort/insertion_sort.go     insertion sort: result sorted + permutation of input
  success/control_flow.go    if/switch/for/range, break/continue/labels, \old, multiple results
  failure/failures.go        bugs and wrong contracts that Why3 must reject
```

Each `.go` file has its generated WhyML next to it (`insertion_sort.mlw`,
`control_flow.mlw`, `failures.mlw`). They are plain Why3 modules and can be
proved without the plugin (or opened in `why3 ide`):

```sh
./tools/dev exec bash -lc 'cd whyml-demo/sort && why3 prove -P cvc5 -t 30 -a split_vc insertion_sort.mlw'
```

`TestDemoModulesUpToDate` fails when they no longer match the translator;
regenerate them with the plugin (the default output is next to the source):

```sh
./tools/dev exec bash -lc 'cd framework && for f in sort/insertion_sort success/control_flow failure/failures; do
    ./build/framework file --plugin whyml ../whyml-demo/$f.go; done'
```

## Running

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
| `prove`   | `false`       | run `why3 prove` after translating               |
| `provers` | `z3,cvc5`     | provers; a goal is proved if one of them proves it |
| `timeout` | `10`          | per-goal time limit in seconds                   |
| `why3`    | `why3`        | Why3 executable                                  |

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

Контракты операторов поддерживают досрочные выходы `breaks`, `continues` и
`returns`. Предикат проверяется, когда соответствующий переход покидает
аннотированный оператор. Например:

```go
func find(a []int, v int) int {
    /*@ loop invariant 0 <= i <= len(a); loop variant len(a) - i; */
    for i := 0; i < len(a); i++ {
        /*@ returns \result == i; continues a[i] != v; */
        {
            if a[i] != v { continue }
            return i
        }
    }
    return -1
}
```

Переход `break`, адресованный циклу или `switch` внутри аннотированного
оператора, считается внутренним. Постусловие `continues` проверяется до
выполнения шага цикла. В `returns` доступны `\result` и `\result_N`.
В постусловиях оператора `\old` обозначает состояние при входе в него.
В таком контракте поддерживаются также `requires`, `ensures` и именованные `behavior`, условия
`assumes` которых вычисляются при входе в оператор. Селекторы `for`, клозы
полноты поведений и другие клозы контрактов операторов пока не поддерживаются.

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
  (`mach.int.Int`), index out of range (`array.Array`), and explicit `panic`
  (must be unreachable).
- **Division:** `/` truncates towards zero and `%` has the sign of the dividend
  (`int.ComputerDivision`), unlike Euclidean division.
- **Termination:** a function whose loops all have a `loop variant` must
  terminate. Loops without one, recursion (GOSL has no `decreases` yet), and
  callers of such functions get `diverges`. Range loops get the variant
  `len(x) - i` automatically.
- Slices are mutable references, like Why3 arrays.

## Not modelled yet

- **Integer overflow.** All integer types are translated to the unbounded
  WhyML `int`; Go integers wrap around (two's complement), so programs that
  overflow can be proved wrongly. Conversions between integer types are the
  identity. Bit operations and shifts are rejected.
- Slicing `a[i:j]`, `append`, capacity, the `nil` literal (a zero-valued
  slice variable is an empty array), strings, floats, maps,
  structs, pointers, methods, closures, `defer`, goroutines, and
  `fallthrough`.
- `assigns`/`loop assigns` (Why3 computes the written locations itself).

Unsupported constructs are reported as errors at their position and the
function is left out of the module.

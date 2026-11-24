# uint64 wraparound versus mathematical integers

These two Go fixtures use GPMA postconditions and the same body:

```go
x = 18446744073709551615 // x is the named uint64 result.
x += 1
return x
```

Go evaluates the addition modulo 2^64, so both functions return zero.
The result is named `x` so the postcondition can refer directly to `x`.
Using `var x uint64` in the body instead would require referring to the
returned value with `\result` in the GPMA postcondition.

Here, “positive” means a reported bug and “negative” means no reported bug.

| Fixture | GPMA postcondition | Go runtime | Expected Gobra result without overflow checks |
| --- | --- | --- | --- |
| `false_positive.go` | `ensures x == 0;` | Holds: x = 0 | Reject: mathematical x = 2^64, giving a false alarm |
| `false_negative.go` | `ensures x > 0;` | Fails: x = 0 | Accept: mathematical x = 2^64, missing the bug |

The adjacent `.gobra` files were generated through GPMA's Go parser,
`front.CollectRawBlocks`, `front.BuildSpecModule`, `bind.Bind`, and
`gobra.GenerateGobra`; they are not handwritten replacements for translation.
GPMA preserves `uint64` and `x += 1`. Gobra's encoding subsequently maps
integer types to Viper `Int` and addition to Viper addition.

`TestUint64FalsePositive` and `TestUint64FalseNegative` in
`../../uint64_semantics_test.go` first check the actual Go return values,
then parse and translate the corresponding fixture, compare the generated
Gobra with the checked-in file, and check the expected verifier outcome.
The false-positive test requires a postcondition diagnostic, rather than
treating an unrelated verifier error as evidence of a false alarm.

The verifier tests are opt-in behind the `gobra_uint64` build tag, use an
existing native Gobra installation, and explicitly disable overflow checks.
They are excluded from `./tools/dev check`. Under the private checkout
instructions, Gobra tests and verifier backends must not run; the private
development image also has no Gobra or Z3. Translation and the Go runtime
values were checked inside that image; the verifier outcomes above are
expectations, not observed verification results.

The existing spec builder always returns a populated module together with
the placeholder error `BuildSpecModuleACSL_ANTLR not implemented`. The test
helper tolerates only that specific error and requires a parsed postcondition,
following the existing framework's use of the populated module.

Enabling GPMA's `gobra:check_overflow:true` passes `--overflow` to Gobra.
This adds overflow proof obligations; it does not model legal Go wraparound.
Both fixtures intentionally overflow, so checking for overflow changes the
verification question.

References:

- [Go specification: integer overflow](https://go.dev/ref/spec#Integer_overflow)
- [Gobra integer encoding](https://github.com/viperproject/gobra/blob/master/src/main/scala/viper/gobra/translator/encodings/IntEncoding.scala)
- [Gobra overflow configuration](https://github.com/viperproject/gobra/blob/master/src/main/scala/viper/gobra/frontend/Config.scala)
- [Viper's unbounded integers](https://viper.ethz.ch/tutorial/expressions-integer.html)

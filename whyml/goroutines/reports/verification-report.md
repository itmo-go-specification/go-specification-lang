# Отчёт о проверке Go−

Запуск 2026-12-12T23:18:25+03:00.

Команды выполнены из `whyml/goroutines` для ядра, тестов и примеров из `whyml-demo/goroutines`. В таблицах указана сумма времени решателя по подцелям свойства.
Учитываются отдельные цели после указанных преобразований. Повторные попытки учитываются отдельно.

## Окружение запуска

- `why3 --version` — Why3 platform, version 1.9.0
- `alt-ergo --version` — v2.6.4-1-g997f541
- `z3 --version` — Z3 version 4.13.3 - 64 bit
- `cvc5 --version` — This is cvc5 version 1.3.2
- `go version` — go version go1.26.0 linux/amd64
- `ocaml -version` — The OCaml toplevel, version 5.4.0
- `opam --version` — 2.5.0
- `python3 --version` — Python 3.14.4

Регистрация решателей по `why3 config list-provers`

```
Alt-Ergo
Alt-Ergo  (BV)
Alt-Ergo  (FPA)
Alt-Ergo  (counterexamples)
CVC5 1.3.2
CVC5 1.3.2 (counterexamples)
CVC5 1.3.2 (strings)
CVC5 1.3.2 (strings+counterexamples)
Z3 4.13.3
Z3 4.13.3 (counterexamples)
Z3 4.13.3 (noBV)
```

Why3 не распознал номер версии Alt-Ergo. Выше приведён ответ бинарника.

## Позитивные VC

Позитивные VC — доказано 143/143, не решено 0, попыток 143, Timeout 0, Unknown 0. Время 8.822 с.

| Module | Property | Prover | Status | Time |
|---|---|---|---|---|
| channel | `make'vc` | alt-ergo | Valid × 1 | 0.0050 s |
| channel | `send'vc` | alt-ergo | Valid × 1 | 0.0115 s |
| channel | `recv'vc` | alt-ergo | Valid × 1 | 0.0078 s |
| channel | `membership` | alt-ergo | Valid × 1 | 0.0109 s |
| channel | `forward_prefix` | alt-ergo | Valid × 1 | 0.0076 s |
| channel | `ordered_append` | alt-ergo | Valid × 1 | 0.0815 s |
| channel | `echo_step'vc` | alt-ergo | Valid × 1 | 0.0143 s |
| channel | `forward_satisfaction'vc` | alt-ergo | Valid × 1 | 0.0049 s |
| progress | `sync'vc` | z3 | Valid × 1 | 0.0058 s |
| progress | `transfer'vc` | z3 | Valid × 1 | 0.0054 s |
| progress | `delegate'vc` | z3 | Valid × 1 | 0.0032 s |
| primes | `sufficient` | alt-ergo | Valid × 1 | 0.0298 s |
| primes | `survive'vc` | alt-ergo | Valid × 1 | 0.0103 s |
| primes | `first_prime'vc` | alt-ergo | Valid × 2 | 0.0170 s |
| primes | `factorial'vc` | alt-ergo | Valid × 3 | 0.0819 s |
| primes | `factor'vc` | alt-ergo | Valid × 5 | 0.1824 s |
| primes | `larger'vc` | alt-ergo | Valid × 7 | 0.0583 s |
| streams | `simple'vc` | z3 | Valid × 1 | 0.0066 s |
| streams | `echo_accept'vc` | z3 | Valid × 1 | 0.0020 s |
| streams | `echo_resume'vc` | z3 | Valid × 1 | 0.0020 s |
| streams | `echo'vc` | z3 | Valid × 1 | 0.0115 s |
| streams | `consume'vc` | z3 | Valid × 1 | 0.0052 s |
| add | `direct'vc` | cvc5 | Valid × 1 | 0.0081 s |
| add | `summer'vc` | cvc5 | Valid × 1 | 0.0080 s |
| add | `adder'vc` | cvc5 | Valid × 1 | 0.0068 s |
| pipeline | `empty'vc` | alt-ergo | Valid × 1 | 0.0285 s |
| pipeline | `append'vc` | alt-ergo | Valid × 2 | 0.0614 s |
| pipeline | `skip'vc` | alt-ergo | Valid × 1 | 0.0475 s |
| pipeline | `divisor_contract'vc` | alt-ergo | Valid × 9 | 0.1317 s |
| pipeline | `fresh_prime'vc` | alt-ergo | Valid × 4 | 0.0770 s |
| pipeline | `pass'vc` | alt-ergo | Valid × 2 | 0.0661 s |
| pipeline | `filter_contract'vc` | alt-ergo | Valid × 3 | 0.7091 s |
| pipeline | `reject'vc` | alt-ergo | Valid × 1 | 0.0253 s |
| pipeline | `node'vc` | alt-ergo | Valid × 1 | 0.0273 s |
| pipeline | `dropped'vc` | alt-ergo | Valid × 7 | 0.0970 s |
| pipeline | `pump'vc` | alt-ergo | Valid × 33 | 0.6569 s |
| sieve | `boot'vc` | alt-ergo | Valid × 2 | 0.0837 s |
| sieve | `publish'vc` | alt-ergo | Valid × 2 | 0.1527 s |
| sieve | `forward'vc` | alt-ergo | Valid × 7 | 0.2093 s |
| sieve | `next'vc` | alt-ergo | Valid × 13 | 1.9190 s |
| sieve | `main'vc` | alt-ergo | Valid × 9 | 0.2819 s |
| reachable | `reachable'vc` | z3 | Valid × 1 | 0.0048 s |
| first_rounds | `first_rounds'vc` | alt-ergo | Valid × 7 | 0.1003 s |

## Негативные проверки

Негативные проверки — доказано 12/12, не решено 0, попыток 12, Timeout 0, Unknown 0. Время 0.601 с.

| Module | Property | Prover | Status | Time |
|---|---|---|---|---|
| witnesses | `crossed` | alt-ergo | Valid × 1 | 0.0100 s |
| witnesses | `missing_sender` | alt-ergo | Valid × 1 | 0.0080 s |
| witnesses | `missing_reader` | alt-ergo | Valid × 1 | 0.0073 s |
| witnesses | `corrupted_prefix` | alt-ergo | Valid × 1 | 0.0084 s |
| witnesses | `wrong_value` | alt-ergo | Valid × 1 | 0.0071 s |
| witnesses | `failed_promise` | alt-ergo | Valid × 1 | 0.0072 s |
| witnesses | `two_readers` | alt-ergo | Valid × 1 | 0.0081 s |
| witnesses | `two_writers` | alt-ergo | Valid × 1 | 0.0088 s |
| witnesses | `stalled_rank` | alt-ergo | Valid × 1 | 0.0081 s |
| witnesses | `busy_filter` | alt-ergo | Valid × 1 | 0.0113 s |
| cmp | `vacuous` | z3 | Valid × 1 | 0.0030 s |
| cmp | `unreachable` | z3 | Valid × 1 | 0.0030 s |

## Исполняемые проверки

Для go test задано `GOFLAGS=-count=1 -timeout=60s -v`.

- `go test ./...` — OK, 0.101 с
- `go test -race ./...` — OK, 1.160 с
- `go vet ./...` — OK, 0.033 с
- `go -C ../../whyml-demo/goroutines build -o /dev/null .` — OK, 0.091 с
- `go -C ../../whyml-demo/goroutines vet ./...` — OK, 0.034 с
- `/usr/bin/python3 -m unittest discover -s tests` — OK, 0.035 с

Общее время 10.943 с.

## Границы вывода

Valid в негативной группе подтверждает свидетельства нарушений и две формулы демонстрации cmp.
См. [разбор результатов](../docs/results.md) и [допущения](../docs/limitations.md).
Перенос на планировщик Go, переполнение и завершение всех горутин не доказаны.
Запуск ограничен проверкой горутин. Ранее выполненные проверки соседних модулей описаны в docs/results.md.

## Команды

```sh
why3 prove -L core -L ../../whyml-demo/goroutines/models --type-only core/channel.mlw core/progress.mlw core/primes.mlw ../../whyml-demo/goroutines/models/streams.mlw ../../whyml-demo/goroutines/models/add.mlw ../../whyml-demo/goroutines/models/pipeline.mlw ../../whyml-demo/goroutines/models/sieve.mlw tests/positive/reachable.mlw tests/positive/first_rounds.mlw
why3 prove -L core -L ../../whyml-demo/goroutines/models --json -P alt-ergo -t 5 core/channel.mlw
why3 prove -L core -L ../../whyml-demo/goroutines/models --json -P z3 -t 5 core/progress.mlw
why3 prove -L core -L ../../whyml-demo/goroutines/models -a split_vc --json -P alt-ergo -t 5 core/primes.mlw
why3 prove -L core -L ../../whyml-demo/goroutines/models --json -P z3 -t 5 ../../whyml-demo/goroutines/models/streams.mlw
why3 prove -L core -L ../../whyml-demo/goroutines/models --json -P cvc5 -t 5 ../../whyml-demo/goroutines/models/add.mlw
why3 prove -L core -L ../../whyml-demo/goroutines/models -a split_vc --json -P alt-ergo -t 5 ../../whyml-demo/goroutines/models/pipeline.mlw
why3 prove -L core -L ../../whyml-demo/goroutines/models -a split_vc --json -P alt-ergo -t 5 ../../whyml-demo/goroutines/models/sieve.mlw
why3 prove -L core -L ../../whyml-demo/goroutines/models --json -P z3 -t 5 tests/positive/reachable.mlw
why3 prove -L core -L ../../whyml-demo/goroutines/models -a split_vc --json -P alt-ergo -t 5 tests/positive/first_rounds.mlw
why3 prove -L core -L ../../whyml-demo/goroutines/models --type-only tests/negative/witnesses.mlw tests/negative/cmp.mlw
why3 prove -L core -L ../../whyml-demo/goroutines/models --json -P alt-ergo -t 5 tests/negative/witnesses.mlw
why3 prove -L core -L ../../whyml-demo/goroutines/models --json -P z3 -t 5 tests/negative/cmp.mlw
go test ./...
go test -race ./...
go vet ./...
go -C ../../whyml-demo/goroutines build -o /dev/null .
go -C ../../whyml-demo/goroutines vet ./...
/usr/bin/python3 -m unittest discover -s tests
```

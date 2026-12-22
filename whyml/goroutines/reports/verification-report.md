# Отчёт о проверке Go−

Запуск 2026-12-14T00:41:15+03:00 из `whyml/goroutines`.

`make report PROVERS="auto" TIMEOUT=5`

В таблицах указана сумма времени решателя по подцелям. Состав целей и преобразования заданы в [реестре](../cmd/check/suite.go).

## Окружение запуска

- `why3 --version` — Why3 platform, version 1.9.0
- `alt-ergo --version` — v2.6.4-1-g997f541
- `z3 --version` — Z3 version 4.13.3 - 64 bit
- `cvc5 --version` — This is cvc5 version 1.3.2
- `go version` — go version go1.26.0 linux/amd64
- `ocaml -version` — The OCaml toplevel, version 5.4.0
- `opam --version` — 2.5.0

Регистрация решателей в Why3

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

## Позитивные VC

Позитивные VC — доказано 143/143, не решено 0, попыток 143, Timeout 0, Unknown 0. Время 8.780 с.

| Module | Property | Prover | Status | Time |
|---|---|---|---|---|
| channel | `make'vc` | alt-ergo | Valid × 1 | 0.0083 s |
| channel | `send'vc` | alt-ergo | Valid × 1 | 0.0083 s |
| channel | `recv'vc` | alt-ergo | Valid × 1 | 0.0092 s |
| channel | `membership` | alt-ergo | Valid × 1 | 0.0058 s |
| channel | `forward_prefix` | alt-ergo | Valid × 1 | 0.0112 s |
| channel | `ordered_append` | alt-ergo | Valid × 1 | 0.0750 s |
| channel | `echo_step'vc` | alt-ergo | Valid × 1 | 0.0165 s |
| channel | `forward_satisfaction'vc` | alt-ergo | Valid × 1 | 0.0109 s |
| progress | `sync'vc` | z3 | Valid × 1 | 0.0043 s |
| progress | `transfer'vc` | z3 | Valid × 1 | 0.0052 s |
| progress | `delegate'vc` | z3 | Valid × 1 | 0.0042 s |
| primes | `sufficient` | alt-ergo | Valid × 1 | 0.0332 s |
| primes | `survive'vc` | alt-ergo | Valid × 1 | 0.0080 s |
| primes | `first_prime'vc` | alt-ergo | Valid × 2 | 0.0137 s |
| primes | `factorial'vc` | alt-ergo | Valid × 3 | 0.0768 s |
| primes | `factor'vc` | alt-ergo | Valid × 5 | 0.1785 s |
| primes | `larger'vc` | alt-ergo | Valid × 7 | 0.0630 s |
| streams | `simple'vc` | z3 | Valid × 1 | 0.0010 s |
| streams | `echo_accept'vc` | z3 | Valid × 1 | 0.0043 s |
| streams | `echo_resume'vc` | z3 | Valid × 1 | 0.0040 s |
| streams | `echo'vc` | z3 | Valid × 1 | 0.0102 s |
| streams | `consume'vc` | z3 | Valid × 1 | 0.0074 s |
| add | `direct'vc` | cvc5 | Valid × 1 | 0.0068 s |
| add | `summer'vc` | cvc5 | Valid × 1 | 0.0083 s |
| add | `adder'vc` | cvc5 | Valid × 1 | 0.0080 s |
| pipeline | `empty'vc` | alt-ergo | Valid × 1 | 0.0286 s |
| pipeline | `append'vc` | alt-ergo | Valid × 2 | 0.0593 s |
| pipeline | `skip'vc` | alt-ergo | Valid × 1 | 0.0485 s |
| pipeline | `divisor_contract'vc` | alt-ergo | Valid × 9 | 0.1367 s |
| pipeline | `fresh_prime'vc` | alt-ergo | Valid × 4 | 0.0749 s |
| pipeline | `pass'vc` | alt-ergo | Valid × 2 | 0.0666 s |
| pipeline | `filter_contract'vc` | alt-ergo | Valid × 3 | 0.7275 s |
| pipeline | `reject'vc` | alt-ergo | Valid × 1 | 0.0215 s |
| pipeline | `node'vc` | alt-ergo | Valid × 1 | 0.0298 s |
| pipeline | `dropped'vc` | alt-ergo | Valid × 7 | 0.0874 s |
| pipeline | `pump'vc` | alt-ergo | Valid × 33 | 0.6521 s |
| sieve | `boot'vc` | alt-ergo | Valid × 2 | 0.0822 s |
| sieve | `publish'vc` | alt-ergo | Valid × 2 | 0.1571 s |
| sieve | `forward'vc` | alt-ergo | Valid × 7 | 0.2059 s |
| sieve | `next'vc` | alt-ergo | Valid × 13 | 1.9322 s |
| sieve | `main'vc` | alt-ergo | Valid × 9 | 0.2747 s |
| reachable | `reachable'vc` | z3 | Valid × 1 | 0.0081 s |
| first_rounds | `first_rounds'vc` | alt-ergo | Valid × 7 | 0.1014 s |


## Негативные проверки

Негативные проверки — доказано 12/12, не решено 0, попыток 12, Timeout 0, Unknown 0. Время 0.589 с.

| Module | Property | Prover | Status | Time |
|---|---|---|---|---|
| witnesses | `crossed` | alt-ergo | Valid × 1 | 0.0116 s |
| witnesses | `missing_sender` | alt-ergo | Valid × 1 | 0.0094 s |
| witnesses | `missing_reader` | alt-ergo | Valid × 1 | 0.0089 s |
| witnesses | `corrupted_prefix` | alt-ergo | Valid × 1 | 0.0081 s |
| witnesses | `wrong_value` | alt-ergo | Valid × 1 | 0.0090 s |
| witnesses | `failed_promise` | alt-ergo | Valid × 1 | 0.0105 s |
| witnesses | `two_readers` | alt-ergo | Valid × 1 | 0.0052 s |
| witnesses | `two_writers` | alt-ergo | Valid × 1 | 0.0051 s |
| witnesses | `stalled_rank` | alt-ergo | Valid × 1 | 0.0068 s |
| witnesses | `busy_filter` | alt-ergo | Valid × 1 | 0.0076 s |
| cmp | `vacuous` | z3 | Valid × 1 | 0.0000 s |
| cmp | `unreachable` | z3 | Valid × 1 | 0.0039 s |


## Автоматический выбор точек входа

- finite.go:22 — Echo: skipped: protocol results must be unnamed ints (function Echo not translated)
- finite.go:40 — Consume: skipped: protocol results must be unnamed ints (function Consume not translated)
- sieve.go:22 — RunSieve: skipped: recursive spawn requires a manual progress model (function RunSieve not translated)

Сборка GPMA и пакетная генерация из `examples` заняли 1.745 с. Получено модулей WhyML — 5.

## Перевод Go через плагин whyml

Перевод Go через плагин whyml — доказано 41/41, не решено 0, попыток 41, Timeout 0, Unknown 0. Время 1.542 с.

| Module | Property | Prover | Status | Time |
|---|---|---|---|---|
| Simple | `simple'vc` | z3 | Valid × 3 | 0.0097 s |
| EchoPair | `echoPair'vc` | z3 | Valid × 9 | 0.0206 s |
| ConsumePair | `consumePair'vc` | z3 | Valid × 5 | 0.0136 s |
| Summer | `summer1'vc` | z3 | Valid × 13 | 0.0388 s |
| Adder | `adder1'vc` | z3 | Valid × 11 | 0.0317 s |

- `go -C ../../framework test -count=1 -run '^TestProtocol(Rejected|WorkerFile|NoPartialProof|Translation|Auto.*)$|^TestWhyML(ExitStatus|Package)$' ./plugin/whyml ./cli` — OK, 0.438 с

## Исполняемые проверки

- `go test -count=1 -timeout=60s -v ./...` — OK, 0.141 с
- `go test -race -count=1 -timeout=60s -v ./...` — OK, 1.244 с
- `go vet ./...` — OK, 0.044 с
- `go -C ../../whyml-demo/goroutines build -o /dev/null .` — OK, 0.087 с
- `go -C ../../whyml-demo/goroutines vet ./...` — OK, 0.032 с
- `go -C ../../framework test -count=1 ./why3` — OK, 0.106 с

Общее время 14.814 с.

## Границы вывода

Valid для негативной группы подтверждает свидетельства нарушений и две формулы cmp. Ручные модели и результаты трансляции учтены раздельно. Прогресс всех горутин, планировщик Go и переполнение не доказаны. Отдельные проверки плагина описаны в [результатах](../docs/results.md).

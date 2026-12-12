# Верификация горутин Go− в Why3

Компонент проверяет значения, порядок сообщений и прогресс основной горутины в пяти вручную построенных моделях.

Поддерживаются локальные вычисления, условные ветвления, циклы, создание горутин и межпроцессное взаимодействие посредством синхронных (небуферизованных) каналов передачи целых чисел. Для каждого канала допускается не более одной горутины-отправителя и одной горутины-получателя. Рекурсия решета охраняется обменом. Проверка топологии и перенос из Go выполняются вручную. Рассматриваемая модель не поддерживает буферизованные каналы, оператор select, закрытие каналов (close), нулевые значения каналов (nil), примитивы синхронизации на основе блокировок и разделяемую изменяемую память. Целочисленные значения в формальной модели WhyML представлены математическими целыми числами неограниченной разрядности, поэтому арифметические переполнения не рассматриваются.

## Быстрый старт

Из корня репозитория при настроенном PATH выполните

```sh
cd whyml/goroutines
make detect
make check
make report
```

`detect` создаёт локальную `.why3.conf`. По умолчанию Makefile использует её, если не задана переменная `WHY3CONFIG`. Из корня репозитория доступны `just whyml`, `just whyml report` и `make -C whyml check`. По умолчанию Makefile в `whyml/` выбирает компонент `goroutines`.

Для запуска бесконечного решета из корня репозитория выполните `go run ./whyml-demo/goroutines`. Остановите его через Ctrl+C. Для этого примера достаточно Go.

| Цель | Действие |
|---|---|
| `make verify` | Типизация и доказательство позитивных VC |
| `make negative-tests` | Типизация и доказательство свидетельств нарушений |
| `make test` | Go, race detector, vet и тесты счётчика целей |
| `make check` | Все три группы |
| `make report` | Повторный полный запуск с записью [отчёта](reports/verification-report.md) |

Пример сокращённого вывода для данной ревизии

```text
Позитивные VC — доказано 143/143, не решено 0
Негативные проверки — доказано 12/12, не решено 0
```

## Окружение Linux

Нужны GNU Make, Python ≥ 3.10, Go ≥ 1.25.2 с cgo и компилятором C для `-race`, Why3 1.9.0, Z3, CVC5 и Alt-Ergo. Для сборки через OPAM нужны OCaml, OPAM, pkg-config, заголовки GMP и zlib. На Ubuntu с доступными пакетами их можно подготовить командой `sudo apt install build-essential pkg-config libgmp-dev zlib1g-dev ocaml opam python3 z3 cvc5`. Go установите отдельно при необходимости.

Пример изолированного окружения с системным OCaml 5.4.0

```sh
export OPAMROOT="$HOME/.local/share/opam-whyml"
opam init --bare --no-setup -y
opam switch create local ocaml-system -y
eval "$(opam env --switch=local --set-switch)"
opam install -y why3.1.9.0 alt-ergo.2.6.5
make detect
make check
```

После повторного входа достаточно экспортировать тот же OPAMROOT и выполнить строку с `opam env`. При замене решателей повторите `make detect`. В исследовательском запуске OPAMROOT находился в `/tmp/why-opam`. Локальные пути Make можно задать в игнорируемом `.local.mk`. Для `why3 prove` требуется разрешение на локальный Unix-сокет why3server.

По умолчанию `PROVERS=auto` выбирает один проверенный решатель для каждого файла. Примеры настройки — `make negative-tests PROVERS=alt-ergo TIMEOUT=5` или `make verify PROVERS="alt-ergo z3 cvc5" TIMEOUT=3`. Во втором режиме каждый решатель получает каждую цель. Лимит задан в секундах на попытку. Единственный выбранный решатель может оставить открытые VC.

## Исследование моделей

Для GUI дополнительно нужны GTK 3, GtkSourceView 3 с заголовками и пакет `opam install why3-ide.1.9.0`. В графической сессии из этой директории запустите

```sh
models=../../whyml-demo/goroutines/models
why3 ide -C .why3.conf -L core -L "$models" "$models/sieve.mlw"
```

## Структура

| Каталог от корня репозитория | Назначение |
|---|---|
| [whyml-demo/goroutines](../../whyml-demo/goroutines/) | Точка входа Go, пакет [examples](../../whyml-demo/goroutines/examples/) и [модели примеров](../../whyml-demo/goroutines/models/) |
| [whyml/goroutines/core](core/) | Истории, прогресс и арифметические леммы |
| [whyml/goroutines/tests](tests/) | Позитивные проверки достижимости, негативные модели, тесты Go и Python |
| [whyml/goroutines/scripts](scripts/) | Запуск проверок, учёт VC и генерация отчёта |
| [whyml/goroutines/docs](docs/) и [reports](reports/) | Методика и результаты |

Подробнее см. [формальную модель](docs/formal-model.md), [архитектуру](docs/architecture.md), [методику](docs/verification.md), [ограничения](docs/limitations.md) и [результаты](docs/results.md).

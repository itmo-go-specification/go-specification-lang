# WhyML и Why3 в GPMA

[Плагин WhyML](../framework/plugin/whyml/) переводит Go с контрактами GPMA в WhyML. [Общий пакет Why3](../framework/why3/) запускает решатели и проверяет их ответы. Здесь описана настройка окружения для [последовательных примеров](../whyml-demo/README.md) и [конкурентных программ](goroutines/README.md). Все команды выполняются из корня репозитория.

Плагин поддерживает [локальные интерфейсы Go](interfaces/README.md) с конечным набором целочисленных реализаций.

## Окружение Linux

Для сборки CLI нужны Go ≥ 1.25.2, GNU Make и Java для генерации парсера ANTLR. Для `-race` нужны cgo и компилятор C. Для доказательств нужны Why3 и выбранные решатели. Полный набор проверок использует Z3, CVC5 и Alt-Ergo.

На Ubuntu 26.04 системные зависимости можно установить так

```sh
sudo apt update
sudo apt install build-essential pkg-config libgmp-dev zlib1g-dev ocaml opam \
  golang-go default-jre-headless z3 cvc5
go version
ocamlc -version
```

Для первого запуска создайте отдельное окружение OPAM. Проверенная конфигурация использует системный OCaml 5.4.0, Why3 1.9.0 и пакет Alt-Ergo 2.6.5.

```sh
export OPAMROOT="$HOME/.local/share/opam-whyml"
opam init --bare --no-setup -y
opam switch create local ocaml-system -y
eval "$(opam env --switch=local --set-switch)"
opam install -y why3.1.9.0 alt-ergo.2.6.5
```

## Сборка и регистрация решателей

```sh
make -C framework build
make -C whyml detect
export WHY3CONFIG="$PWD/whyml/goroutines/.why3.conf"
why3 --version
why3 config list-provers
```

Цель `build` генерирует парсер перед компиляцией. `detect` создаёт локальную конфигурацию Why3 в каталоге текущего компонента. Пока компонент по умолчанию — `goroutines`. Эту же конфигурацию можно использовать для последовательных программ. Повторите `detect` после установки или замены решателей. Проверьте, что в списке есть Z3, CVC5 и Alt-Ergo. Для доказательств требуется доступ к локальному Unix-сокету `why3server`.

В новом терминале достаточно восстановить переменные окружения

```sh
export OPAMROOT="$HOME/.local/share/opam-whyml"
eval "$(opam env --switch=local --set-switch)"
export WHY3CONFIG="$PWD/whyml/goroutines/.why3.conf"
```

## Первая проверка

```sh
framework/build/framework file -p whyml \
  -c 'whyml:prove:true;output:/tmp/control_flow.mlw' \
  whyml-demo/success/control_flow.go
```

В режиме `file` без `prove:true` плагин только генерирует модуль. Опции `provers:z3,cvc5`, `timeout:10` и `why3:why3` задают решатели, лимит в секундах на одну цель и путь к исполняемому файлу. В режиме `package` проверка поддерживаемых протоколов включена по умолчанию. [Примеры запуска и границы поддержки горутин](goroutines/README.md).

Для графического интерфейса установите GTK 3 и GtkSourceView 3 с заголовками, затем выполните `opam install why3-ide.1.9.0`. В графической сессии откройте модуль командой `why3 ide /tmp/control_flow.mlw`.

## Библиотеки и условия верификации

- Флаг Why3 `-L каталог` добавляет путь поиска импортируемых модулей. Например, `-L whyml/goroutines/core` позволяет разрешить `use progress.Progress` из `progress.mlw`. Доказательства самих библиотек запускаются отдельно.
- Условие верификации (VC) — логическая цель, например сохранение инварианта или выполнение постусловия. Преобразование `split_vc` может разделить одну цель на несколько подцелей.
- В [реестре регрессионных проверок](goroutines/cmd/check/suite.go) зафиксированы имена и кратности целей после преобразования. Для `Simple` ожидаются три подцели `simple'vc`. Два ответа `Valid` вместо трёх вызовут ошибку состава VC. При обычном запуске CLI для нового файла запись в реестре не требуется.

## Что проверяет CI

[Workflow WhyML](../.github/workflows/whyml.yaml) запускается для изменений в плагине, общем пакете Why3, связанных частях фреймворка, исходниках и моделях WhyML, зависимостях и файлах сборки. Изменения только в документации или в других плагинах его не запускают. Доступен и ручной запуск.

| Этап | Охват |
|---|---|
| `make -C whyml report` | Компонент `goroutines` — библиотеки, ручные модели, негативные свидетельства, генерация из Go, тесты, `-race`, `go vet` и отчёт |
| `framework/build/framework package -p whyml whyml-demo/goroutines/examples build/protocols` | Проверка CLI с настройками по умолчанию |
| `go -C framework test -count=1 -race ./why3 ./plugin/whyml ./cli` | Пакет Why3, CLI и плагин, включая последовательные примеры сортировки, управления потоком и ошибочных контрактов |
| `go -C framework vet ./why3 ./plugin/whyml ./cli` | Статический анализ трёх указанных Go-пакетов |

Workflow сохраняет отчёт и сгенерированные `.mlw` в артефакте `whyml-proofs`. Он не обходит произвольные `.mlw` всего репозитория. Добавляя компонент, включите его проверки и пути в workflow.

Кеш OPAM хранит окружение Why3 и Alt-Ergo. Ключ учитывает версию образа Ubuntu, архитектуру, версии OCaml, OPAM и обоих инструментов. Для принудительного обновления измените префикс ключа `gpma-opam-v1`. При каждом запуске заново выполняются регистрация решателей, генерация моделей, доказательства и тесты.

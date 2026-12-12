# Архитектура

Модуль `gpma/whyml` содержит тесты в `whyml/goroutines/tests`. Они импортируют примеры из отдельного модуля `gpma/whyml-demo`. Оба модуля подключены к `go.work` вместе с `demo` и `framework`. Локальный `replace` в `whyml/go.mod` позволяет запускать тесты и с `GOWORK=off`. Ядро WhyML не импортирует примеры.

Для горутин используются два одноимённых каталога. В диаграмме пути внутри групп отсчитываются от соответствующего каталога. Рецепт `just whyml` вызывает `make -C whyml check`. Верхний Makefile передаёт цель в `$(COMPONENT)`, по умолчанию `goroutines`. Новому компоненту Go можно выделить такую же пару каталогов и собственный Makefile.

```mermaid
flowchart TD
    subgraph verification["whyml/goroutines"]
        C["core/channel.mlw"] --> P["core/progress.mlw"]
        M["core/primes.mlw"]
        F["tests/negative"]
        H["tests/positive"]
        J["tests/runtime"]
        W["Why3 + SMT"]
        R["scripts/check.py"]
        D["reports/verification-report.md"]
    end
    subgraph demo["whyml-demo/goroutines"]
        E["models/streams.mlw"] --> A["models/add.mlw"]
        T["models/pipeline.mlw"] --> S["models/sieve.mlw"]
        G["examples/*.go"] --> B["main.go"]
    end
    C --> E
    P --> E
    M --> T
    P --> T
    A --> F
    E --> H
    S --> H
    H --> W
    F --> W
    S --> W
    A --> W
    G --> J
    J --> R
    W --> R
    R --> D
```

Каждый файл WhyML проверяется отдельно, включая импортируемые библиотеки проекта. Кроме стандартной библиотеки в пути поиска есть только `core` и демонстрационные `models`. Модели тестов передаются как отдельные входные файлы. Реестр целей в `scripts/check.py` охватывает оба каталога. В отчёте имя файла объединяет его модули.

## Взаимодействие в решете

```mermaid
sequenceDiagram
    participant M as main
    participant G as generate
    participant S as sieve 1
    participant F as filter 2
    participant T as sieve 2
    M->>S: go sieve(in, out)
    M->>G: go generate(in)
    G->>S: in, 2
    S->>M: out, 2
    S->>T: go sieve(filt, out)
    S->>F: go filter(in, filt, 2)
    G->>F: in, 3
    F->>T: filt, 3
    T->>M: out, 3
    Note over T: Создаёт следующую пару
    G->>F: in, 4
    Note over F: 4 кратно 2
```

Точка входа Go вызывает `examples.RunSieve()`. После первого ответа горутина `sieve` передаёт запись в out следующей стадии и чтение src своему продолжению `filter`, затем завершается. В WhyML это один логический процесс на стадию. Генератор имеет номер 0, стадии нумеруются с 1, main имеет номер −1. Вход k связывает k−1 и k. Выход 0 соединяет последнюю стадию с main. Рекурсивный вызов `pump` моделирует передачу одного кандидата по уже созданным каналам. Расширение цепочки происходит в ветви Tip.

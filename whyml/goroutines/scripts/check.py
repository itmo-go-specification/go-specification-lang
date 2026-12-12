"""Rebuild VCs with Why3 and verify the inventory before counting answers."""

import argparse
import json
import os
import shlex
import subprocess
import sys
import time
from collections import Counter, defaultdict
from datetime import datetime
from pathlib import Path

DEMO = "../../whyml-demo/goroutines"
MODELS = f"{DEMO}/models"
POSITIVE = "tests/positive"
NEGATIVE = "tests/negative"

# File -> preferred solver, split_vc, required multiplicities per goal.
SUITE = {
    "core/channel.mlw": ("alt-ergo", False, """
        make'vc send'vc recv'vc membership forward_prefix ordered_append
        echo_step'vc forward_satisfaction'vc"""),
    "core/progress.mlw": ("z3", False, "sync'vc transfer'vc delegate'vc"),
    "core/primes.mlw": ("alt-ergo", True, """
        sufficient survive'vc first_prime'vc=2 factorial'vc=3 factor'vc=5 larger'vc=7"""),
    f"{MODELS}/streams.mlw": ("z3", False, """
        simple'vc echo_accept'vc echo_resume'vc echo'vc consume'vc"""),
    f"{MODELS}/add.mlw": ("cvc5", False, "direct'vc summer'vc adder'vc"),
    f"{MODELS}/pipeline.mlw": ("alt-ergo", True, """
        empty'vc append'vc=2 skip'vc divisor_contract'vc=9 fresh_prime'vc=4 pass'vc=2
        filter_contract'vc=3 reject'vc node'vc dropped'vc=7 pump'vc=33"""),
    f"{MODELS}/sieve.mlw": ("alt-ergo", True, """
        boot'vc=2 publish'vc=2 forward'vc=7 next'vc=13 main'vc=9"""),
    f"{POSITIVE}/reachable.mlw": ("z3", False, "reachable'vc"),
    f"{POSITIVE}/first_rounds.mlw": ("alt-ergo", True, "first_rounds'vc=7"),
    f"{NEGATIVE}/witnesses.mlw": ("alt-ergo", False, """
        crossed missing_sender missing_reader corrupted_prefix wrong_value failed_promise
        two_readers two_writers stalled_rank busy_filter"""),
    f"{NEGATIVE}/cmp.mlw": ("z3", False, "vacuous unreachable"),
}
SOLVERS = {"z3", "alt-ergo", "cvc5"}
GO_TESTS = {"TestStreams", "TestAddition", "TestSieve", "TestMissingPartner", "TestCrossedOrder"}


def inventory(spec):
    goals = Counter()
    for entry in spec.split():
        name, _, count = entry.partition("=")
        goals[name] = int(count or 1)
    return goals


def answers(raw, expected):
    decoder = json.JSONDecoder()
    counts = Counter()
    results = {}
    raw = raw.strip()
    while raw:
        obj, end = decoder.raw_decode(raw)
        raw = raw[end:].lstrip()
        term, proof = obj["term"], obj["prover-result"]
        name = term["goal_name"]
        counts[name] += 1
        if proof["answer"] == "Valid" and proof["status"] != "exited with status 0":
            raise ValueError(f"{name} — {proof['status']}")
        results[name, counts[name]] = (proof["answer"], float(proof["time"]))
    if not results or counts != expected:
        raise ValueError(f"Состав VC изменился. Отсутствуют {expected-counts}, лишние {counts-expected}")
    return results


def run(cmd, limit=90, env=None, proving=False):
    proc = subprocess.run(cmd, text=True, capture_output=True, timeout=limit, env=env)
    if proc.stderr:
        print(proc.stderr, file=sys.stderr, end="")
    if proc.returncode and not (proving and proc.returncode == 2):
        raise RuntimeError(f"{shlex.join(cmd)} (код {proc.returncode})\n{proc.stdout[-2000:]}")
    return proc


def prove(negative, commands):
    selected = os.getenv("PROVERS", "auto").split()
    if not selected or (selected != ["auto"] and not set(selected) <= SOLVERS):
        raise ValueError("PROVERS должен быть auto или списком из z3, alt-ergo, cvc5")
    timeout = int(os.getenv("TIMEOUT", "5"))
    if timeout <= 0:
        raise ValueError("TIMEOUT должен быть положительным")
    files = [f for f in SUITE if f.startswith(f"{NEGATIVE}/") == negative]
    dirs = [NEGATIVE] if negative else ["core", MODELS, POSITIVE]
    found = {str(f) for d in dirs for f in Path(d).rglob("*.mlw")}
    if not files or found != set(files):
        raise ValueError(f"Проверьте реестр моделей — {found ^ set(files)}")
    base = ["why3", "prove", "-L", "core", "-L", MODELS]
    typecheck = base + ["--type-only"] + files
    run(typecheck)
    commands.append(shlex.join(typecheck))
    attempts = defaultdict(list)
    for path in files:
        preferred, split, spec = SUITE[path]
        expected = inventory(spec)
        for solver in ([preferred] if selected == ["auto"] else dict.fromkeys(selected)):
            cmd = base + (["-a", "split_vc"] if split else [])
            cmd += ["--json", "-P", solver, "-t", str(timeout), path]
            commands.append(shlex.join(cmd))
            proc = run(cmd, limit=30 + (timeout+2)*expected.total(), proving=True)
            data = answers(proc.stdout, expected)
            if proc.returncode and all(a == "Valid" for a, _ in data.values()):
                raise RuntimeError(f"{path} — неожиданный код {proc.returncode}")
            print(path, solver, dict(Counter(a for a, _ in data.values())), flush=True)
            for (name, i), (answer, seconds) in data.items():
                attempts[path, name, i].append((solver, answer, seconds))
    return attempts


def summarize(attempts):
    missing = [g for g, rows in attempts.items() if not any(a == "Valid" for _, a, _ in rows)]
    statuses = Counter(a for rows in attempts.values() for _, a, _ in rows)
    return missing, statuses


def tests(commands):
    timings = []
    for cmd in (["go", "test", "./..."], ["go", "test", "-race", "./..."], ["go", "vet", "./..."],
                ["go", "-C", DEMO, "build", "-o", os.devnull, "."],
                ["go", "-C", DEMO, "vet", "./..."],
                [sys.executable, "-m", "unittest", "discover", "-s", "tests"]):
        start = time.monotonic()
        env = os.environ.copy()
        if cmd[1] == "test":
            env["GOFLAGS"] = "-count=1 -timeout=60s -v"
        result = run(cmd, limit=180, env=env)
        duration = time.monotonic() - start
        if cmd[1] == "test":
            passed = {line.split()[2] for line in result.stdout.splitlines()
                      if line.startswith("--- PASS: ")}
            if GO_TESTS - passed:
                raise RuntimeError(f"Не выполнялись тесты {GO_TESTS-passed}")
        name = shlex.join(cmd)
        commands.append(name)
        print(f"{name} OK ({duration:.3f} s)")
        timings.append((name, duration))
    return timings


def section(title, attempts, duration):
    missing, stats = summarize(attempts)
    summary = (f"{title} — доказано {len(attempts)-len(missing)}/{len(attempts)}, "
               f"не решено {len(missing)}, попыток {stats.total()}, "
               f"Timeout {stats['Timeout']}, Unknown {sum(v for k,v in stats.items() if k.startswith('Unknown'))}. "
               f"Время {duration:.3f} с.")
    print(summary)
    for g in missing:
        print("Не доказано", g, attempts[g], file=sys.stderr)
    lines = [f"## {title}", "", summary, "", "| Module | Property | Prover | Status | Time |",
             "|---|---|---|---|---|"]
    grouped = defaultdict(list)
    for (path, name, _), rows in attempts.items():
        for prover, status, seconds in rows:
            grouped[path, name, prover, status].append(seconds)
    for (path, name, prover, status), costs in grouped.items():
        lines.append(f"| {Path(path).stem} | `{name}` | {prover} | {status} × {len(costs)} | {sum(costs):.4f} s |")
    unexpected = [status for status in stats if status not in ("Valid", "Timeout")
                  and not status.startswith("Unknown")]
    if unexpected:
        print("Ошибка решателя или опровержение", unexpected, file=sys.stderr)
    return lines, not missing and not unexpected


def main(mode):
    start = time.monotonic()
    report = ["# Отчёт о проверке Go−", "", f"Запуск {datetime.now().astimezone().isoformat(timespec='seconds')}.",
              "", "Команды выполнены из `whyml/goroutines` для ядра, тестов и примеров из `whyml-demo/goroutines`. В таблицах указана сумма времени решателя по подцелям свойства.",
              "Учитываются отдельные цели после указанных преобразований. Повторные попытки учитываются отдельно.", ""]
    commands = []
    ok = True
    if mode != "test":
        config = run(["why3", "config", "list-provers"]).stdout
        if not config.strip():
            raise ValueError("Нет решателей. Запустите make detect")
        if mode == "report":
            report.extend(["## Окружение запуска", ""])
            for tool in ("why3 --version", "alt-ergo --version", "z3 --version", "cvc5 --version",
                         "go version", "ocaml -version", "opam --version", "python3 --version"):
                try:
                    value = run(tool.split()).stdout.splitlines()[0]
                except FileNotFoundError:
                    value = "отсутствует"
                report.append(f"- `{tool}` — {value}")
            report.extend(["", "Регистрация решателей по `why3 config list-provers`", "", "```", "\n".join(line.rstrip() for line in config.splitlines()), "```", ""])
            if "Alt-Ergo" in {line.strip() for line in config.splitlines()}:
                report.extend(["Why3 не распознал номер версии Alt-Ergo. Выше приведён ответ бинарника.", ""])
        for negative, target, title in [(False, "verify", "Позитивные VC"), (True, "negative-tests", "Негативные проверки")]:
            if mode not in (target, "check", "report"):
                continue
            t = time.monotonic()
            data = prove(negative, commands)
            lines, passed = section(title, data, time.monotonic()-t)
            ok &= passed
            report.extend(lines + [""])
    if mode in ("test", "check", "report"):
        report.extend(["## Исполняемые проверки", "", "Для go test задано `GOFLAGS=-count=1 -timeout=60s -v`.", ""])
        for name, duration in tests(commands):
            report.append(f"- `{name}` — OK, {duration:.3f} с")
    if mode == "report":
        report.extend(["", f"Общее время {time.monotonic()-start:.3f} с.", "",
                       "## Границы вывода", "",
                       "Valid в негативной группе подтверждает свидетельства нарушений и две формулы демонстрации cmp.",
                       "См. [разбор результатов](../docs/results.md) и [допущения](../docs/limitations.md).",
                       "Перенос на планировщик Go, переполнение и завершение всех горутин не доказаны.",
                       "Запуск ограничен проверкой горутин. Ранее выполненные проверки соседних модулей описаны в docs/results.md.",
                       "", "## Команды", "", "```sh", *commands, "```", ""])
        Path("reports/verification-report.md").write_text("\n".join(report))
    return 0 if ok else 1


if __name__ == "__main__":
    try:
        parser = argparse.ArgumentParser()
        parser.add_argument("mode", choices=["verify", "negative-tests", "test", "check", "report"])
        sys.exit(main(parser.parse_args().mode))
    except (OSError, ValueError, RuntimeError, KeyError, subprocess.TimeoutExpired) as exc:
        sys.exit(f"Проверка прервана — {exc}")

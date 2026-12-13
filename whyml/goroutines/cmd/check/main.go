// Command check runs the registered proofs separately from Go execution tests.
package main

import (
	"context"
	"encoding/json"
	stderrors "errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"gpma/framework/errors"
	"gpma/framework/why3"
)

func run(args ...string) (string, error) { return runIn("", args...) }
func runIn(dir string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, args[0], args[1:]...)
	cmd.Dir = dir
	cmd.WaitDelay = 2 * time.Second
	cmd.Stderr = os.Stderr
	out, err := cmd.Output()
	if ctx.Err() != nil {
		err = ctx.Err()
	}
	if err != nil {
		return "", fmt.Errorf("%s: %w\n%s", strings.Join(args, " "), err, out)
	}
	return strings.TrimSpace(string(out)), nil
}

func selectModels(negative bool) ([]model, error) {
	dirs := []string{"core", models, "tests/positive"}
	if negative {
		dirs = []string{"tests/negative"}
	}
	files := map[string]bool{}
	for _, dir := range dirs {
		err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
			if err == nil && !d.IsDir() && filepath.Ext(path) == ".mlw" {
				files[path] = true
			}
			return err
		})
		if err != nil {
			return nil, err
		}
	}
	var list []model
	for _, m := range suite {
		if strings.HasPrefix(m.path, "tests/negative/") != negative {
			continue
		}
		if !files[m.path] || len(m.goals) == 0 {
			return nil, fmt.Errorf("проверьте реестр VC для %s", m.path)
		}
		delete(files, m.path)
		list = append(list, m)
	}
	if len(files) > 0 || len(list) == 0 {
		return nil, fmt.Errorf("нарушен состав набора моделей, вне реестра %v", files)
	}
	return list, nil
}

func settings() (why3.ProveConfig, error) {
	cfg := why3.ProveConfig{Why3: "why3", Libraries: []string{"core", models}, Timeout: 5}
	if v, ok := os.LookupEnv("TIMEOUT"); ok {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 {
			return cfg, fmt.Errorf("TIMEOUT должен быть положительным целым")
		}
		cfg.Timeout = n
	}
	if v, ok := os.LookupEnv("PROVERS"); ok && v != "auto" {
		for _, p := range strings.Fields(v) {
			if p != "z3" && p != "cvc5" && p != "alt-ergo" {
				return cfg, fmt.Errorf("неизвестный решатель %q", p)
			}
			if !slices.Contains(cfg.Provers, p) {
				cfg.Provers = append(cfg.Provers, p)
			}
		}
		if len(cfg.Provers) == 0 {
			return cfg, fmt.Errorf("PROVERS пуст")
		}
	}
	return cfg, nil
}

type report struct {
	strings.Builder
	failed bool
}

type row struct{ name, solver, status string }

func (r *report) prove(negative bool, cfg why3.ProveConfig) error {
	title := "Позитивные VC"
	if negative {
		title = "Негативные проверки"
	}
	list, err := selectModels(negative)
	if err != nil {
		return err
	}
	return r.proveModels(title, cfg, list)
}

// Generate each module in isolation through the same CLI as a user would.
// Keep the Go checker independent of ANTLR when only checking manual models.
func (r *report) plugin(cfg why3.ProveConfig) (err error) {
	start := time.Now()
	dir, err := os.MkdirTemp("", "gpma-protocol-")
	if err != nil {
		return err
	}
	defer func() {
		if cleanupErr := os.RemoveAll(dir); cleanupErr != nil {
			err = stderrors.Join(err, cleanupErr)
		}
	}()
	if _, err := run("make", "-C", "../../framework", "gosl_parser"); err != nil {
		return err
	}
	bin := filepath.Join(dir, "gpma")
	if _, err := run("go", "-C", "../../framework", "build", "-o", bin, "./cli"); err != nil {
		return err
	}
	src, err := filepath.Abs(demo + "/examples")
	if err != nil {
		return err
	}
	generated := filepath.Join(dir, "generated")
	log, err := runIn(dir, bin, "package", "-p", "whyml", "-ef", "json", "-c", "whyml:prove:false", src, generated)
	if err != nil {
		return err
	}
	var output struct {
		Errors []errors.Error `json:"errors"`
	}
	if err := json.Unmarshal([]byte(log), &output); err != nil {
		return fmt.Errorf("диагностика GPMA: %w", err)
	}
	r.WriteString("\n## Автоматический выбор точек входа\n\n")
	for _, d := range output.Errors {
		if d.Severity == errors.SeverityWarning {
			warning := fmt.Sprintf("%s:%d — %s", filepath.Base(d.Position.File), d.Position.Line, d.Message)
			fmt.Println(warning)
			fmt.Fprintf(&r.Builder, "- %s\n", warning)
		}
	}
	files, err := os.ReadDir(generated)
	if err != nil {
		return err
	}
	if len(files) != len(protocols) {
		return fmt.Errorf("состав результатов пакетной проверки изменился, проверьте реестр protocols")
	}
	var list []model
	for _, m := range protocols {
		path := filepath.Join(generated, m.entry+".mlw")
		if _, err := os.Stat(path); err != nil {
			return fmt.Errorf("ожидался модуль %s: %w", m.entry, err)
		}
		list = append(list, model{path, "z3", true, map[string]int{m.goal: m.count}})
	}
	fmt.Fprintf(&r.Builder, "\nСборка GPMA и пакетная генерация из `examples` заняли %.3f с. Получено модулей WhyML — %d.\n", time.Since(start).Seconds(), len(list))
	cfg.Libraries = []string{"core"}
	if err := r.proveModels("Перевод Go через плагин whyml", cfg, list); err != nil {
		return err
	}
	return r.testCommand([]string{"go", "-C", "../../framework", "test", "-count=1", "-run", "^TestProtocol(Rejected|WorkerFile|NoPartialProof|Translation|Auto.*)$|^TestWhyML(ExitStatus|Package)$", "./plugin/whyml", "./cli"})

}

func (r *report) proveModels(title string, cfg why3.ProveConfig, list []model) error {
	start := time.Now()
	args := []string{"why3", "prove", "--type-only"}
	for _, lib := range cfg.Libraries {
		args = append(args, "-L", lib)
	}
	for _, m := range list {
		args = append(args, m.path)
	}
	if _, err := run(args...); err != nil {
		return err
	}
	var total, valid, attempts, timeouts, unknown int
	var table strings.Builder
	table.WriteString("| Module | Property | Prover | Status | Time |\n|---|---|---|---|---|\n")
	selected := cfg.Provers
	for _, m := range list {
		if len(selected) == 0 {
			cfg.Provers = []string{m.solver}
		}
		cfg.NoSplit, cfg.Expected = !m.split, m.goals
		count := 0
		for _, n := range m.goals {
			count += n
		}
		cfg.Overall = time.Duration(30+count*(cfg.Timeout+2)) * time.Second
		goals, err := why3.Prove(context.Background(), cfg, m.path)
		if err != nil {
			return fmt.Errorf("%s: %w", m.path, err)
		}
		total += len(goals)
		var rows []row
		counts := map[row]int{}
		costs := map[row]float64{}
		for _, g := range goals {
			if g.Proved {
				valid++
			} else {
				fmt.Fprintln(os.Stderr, "Не доказано", m.path, g, g.Answers)
			}
			for _, p := range cfg.Provers {
				k := row{g.Goal, p, g.Answers[p]}
				if counts[k] == 0 {
					rows = append(rows, k)
				}
				counts[k]++
				costs[k] += g.Times[p]
				attempts++
				if k.status == "Timeout" {
					timeouts++
				}
				if strings.HasPrefix(k.status, "Unknown") {
					unknown++
				}
			}
		}
		for _, k := range rows {
			fmt.Fprintf(&table, "| %s | `%s` | %s | %s × %d | %.4f s |\n", strings.TrimSuffix(filepath.Base(m.path), ".mlw"), k.name, k.solver, k.status, counts[k], costs[k])
		}
		fmt.Println(m.path, cfg.Provers, len(goals), "VC")
	}
	summary := fmt.Sprintf("%s — доказано %d/%d, не решено %d, попыток %d, Timeout %d, Unknown %d. Время %.3f с.", title, valid, total, total-valid, attempts, timeouts, unknown, time.Since(start).Seconds())
	fmt.Println(summary)
	fmt.Fprintf(&r.Builder, "\n## %s\n\n%s\n\n%s", title, summary, table.String())
	r.WriteString("\n")
	r.failed = r.failed || valid != total
	return nil
}

func (r *report) tests() error {
	r.WriteString("\n## Исполняемые проверки\n\n")
	for _, cmd := range [][]string{
		{"go", "test", "-count=1", "-timeout=60s", "-v", "./..."},
		{"go", "test", "-race", "-count=1", "-timeout=60s", "-v", "./..."},
		{"go", "vet", "./..."}, {"go", "-C", demo, "build", "-o", os.DevNull, "."}, {"go", "-C", demo, "vet", "./..."},
		{"go", "-C", "../../framework", "test", "-count=1", "./why3"},
	} {
		if err := r.testCommand(cmd); err != nil {
			return err
		}
	}
	return nil
}

func (r *report) testCommand(cmd []string) error {
	start := time.Now()
	out, err := run(cmd...)
	if err != nil {
		return err
	}
	if cmd[1] == "test" {
		for _, test := range []string{"TestStreams", "TestAddition", "TestSieve", "TestMissingPartner", "TestCrossedOrder"} {
			if !strings.Contains(out, "--- PASS: "+test+" (") {
				return fmt.Errorf("не выполнен %s", test)
			}
		}
	}
	for i, part := range cmd {
		if strings.ContainsAny(part, "|()$") {
			cmd[i] = "'" + part + "'"
		}
	}
	line := fmt.Sprintf("- `%s` — OK, %.3f с\n", strings.Join(cmd, " "), time.Since(start).Seconds())
	fmt.Print(line)
	r.WriteString(line)
	return nil
}

func check(mode string) error {
	start := time.Now()
	var r report
	if mode == "test" {
		return r.tests()
	}
	cfg, err := settings()
	if err != nil {
		return err
	}
	config, err := run("why3", "config", "list-provers")
	if err != nil {
		return err
	}
	if config == "" {
		return fmt.Errorf("нет решателей, запустите make detect")
	}
	if mode == "report" {
		provers := strings.Join(cfg.Provers, " ")
		if provers == "" {
			provers = "auto"
		}
		fmt.Fprintf(&r.Builder, "# Отчёт о проверке Go−\n\nЗапуск %s из `whyml/goroutines`.\n\n`make report PROVERS=%q TIMEOUT=%d`\n\nВ таблицах указана сумма времени решателя по подцелям. Состав целей и преобразования заданы в [реестре](../cmd/check/suite.go).\n\n## Окружение запуска\n\n", start.Format(time.RFC3339), provers, cfg.Timeout)
		for _, tool := range []string{"why3 --version", "alt-ergo --version", "z3 --version", "cvc5 --version", "go version", "ocaml -version", "opam --version"} {
			value, err := run(strings.Fields(tool)...)
			if err != nil {
				value = err.Error()
			}
			first, _, _ := strings.Cut(value, "\n")
			fmt.Fprintf(&r.Builder, "- `%s` — %s\n", tool, first)
		}
		lines := strings.Split(config, "\n")
		for i, line := range lines {
			lines[i] = strings.TrimSpace(line)
		}
		config = strings.Join(lines, "\n")
		fmt.Fprintf(&r.Builder, "\nРегистрация решателей в Why3\n\n```\n%s\n```\n", config)
	}
	if mode != "negative-tests" && mode != "plugin" {
		if err := r.prove(false, cfg); err != nil {
			return err
		}
	}
	if mode != "verify" && mode != "plugin" {
		if err := r.prove(true, cfg); err != nil {
			return err
		}
	}
	if mode == "plugin" || mode == "check" || mode == "report" {
		if err := r.plugin(cfg); err != nil {
			return err
		}
	}
	if mode == "check" || mode == "report" {
		if err := r.tests(); err != nil {
			return err
		}
	}
	if mode == "report" {
		fmt.Fprintf(&r.Builder, "\nОбщее время %.3f с.\n\n## Границы вывода\n\nValid для негативной группы подтверждает свидетельства нарушений и две формулы cmp. Ручные модели и результаты трансляции учтены раздельно. Прогресс всех горутин, планировщик Go и переполнение не доказаны. Отдельные проверки плагина описаны в [результатах](../docs/results.md).\n", time.Since(start).Seconds())
		if err := os.WriteFile("reports/verification-report.md", []byte(r.String()), 0644); err != nil {
			return err
		}
	}
	if r.failed {
		return fmt.Errorf("остались недоказанные VC")
	}
	return nil
}

func main() {
	if len(os.Args) != 2 || !slices.Contains([]string{"verify", "plugin", "negative-tests", "test", "check", "report"}, os.Args[1]) {
		fmt.Fprintln(os.Stderr, "usage: check verify|plugin|negative-tests|test|check|report")
		os.Exit(2)
	}
	if err := check(os.Args[1]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

package why3

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const valid = `{"term":{"goal_name":"step"},"prover-result":{"answer":"Valid","time":0.01,"status":"exited with status 0"}}`

func fake(t *testing.T, body string) ProveConfig {
	t.Helper()
	bin := filepath.Join(t.TempDir(), "why3")
	if err := os.WriteFile(bin, []byte("#!/bin/sh\n"+body+"\n"), 0755); err != nil {
		t.Fatal(err)
	}
	return ProveConfig{Why3: bin, Provers: []string{"z3"}, Timeout: 1, Overall: time.Second * 5}
}

func TestInventory(t *testing.T) {
	for _, raw := range []string{"", valid, valid + valid + valid, valid + "broken", valid + strings.Replace(valid, "step", "wrong", 1), valid + strings.Replace(valid, "status 0", "status 1", 1), valid + "{}"} {
		cfg := fake(t, "echo '"+raw+"'")
		cfg.Expected = map[string]int{"step": 2}
		if _, err := Prove(t.Context(), cfg, "model.mlw"); err == nil {
			t.Errorf("accepted %q", raw)
		}
	}
	cfg := fake(t, "echo '"+valid+valid+"'")
	cfg.Expected = map[string]int{"step": 2}
	if g, err := Prove(t.Context(), cfg, "model.mlw"); err != nil || len(g) != 2 {
		t.Fatal(g, err)
	}
}

func TestPortfolio(t *testing.T) {
	for _, answer := range []string{"Timeout", "Unknown", "Invalid", "Failure"} {
		cfg := fake(t, "if [ \"$3\" = z3 ]; then echo '"+strings.Replace(valid, "Valid", answer, 1)+"'; exit 2; fi\necho '"+valid+"'")
		g, err := Prove(t.Context(), cfg, "model.mlw")
		if answer == "Invalid" || answer == "Failure" {
			if err == nil {
				t.Errorf("ignored %s", answer)
			}
			continue
		}
		if err != nil || g[0].Proved {
			t.Fatal(answer, g, err)
		}
		cfg.Provers = append(cfg.Provers, "cvc5")
		g, err = Prove(t.Context(), cfg, "model.mlw")
		if err != nil || !g[0].Proved || g[0].Answers["z3"] != answer || g[0].Times["cvc5"] != 0.01 {
			t.Fatal(answer, g, err)
		}
	}
}

func TestUnknownAnswerRetainsReason(t *testing.T) {
	raw := strings.Replace(valid, "Valid", `Unknown\n(sat)`, 1)
	cfg := fake(t, "printf '%s\\n' '"+raw+"'; exit 2")
	goals, err := Prove(t.Context(), cfg, "model.mlw")
	if err != nil || len(goals) != 1 || goals[0].Proved || goals[0].Answers["z3"] != "Unknown (sat)" {
		t.Fatal(goals, err)
	}
}

func TestAbnormalExitAndMismatchedGoals(t *testing.T) {
	for _, body := range []string{"echo '" + valid + "'; exit 1", "echo '" + valid + "'; exit 2", "if [ \"$3\" = z3 ]; then echo '" + valid + "'; else echo '" + strings.Replace(valid, "step", "other", 1) + "'; fi"} {
		cfg := fake(t, body)
		cfg.Provers = []string{"z3", "cvc5"}
		if _, err := Prove(t.Context(), cfg, "model.mlw"); err == nil {
			t.Error(body)
		}
	}
}

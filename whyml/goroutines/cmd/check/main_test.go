package main

import "testing"

func TestSettings(t *testing.T) {
	t.Setenv("PROVERS", "z3 z3 cvc5")
	t.Setenv("TIMEOUT", "4")
	cfg, err := settings()
	if err != nil || cfg.Timeout != 4 || len(cfg.Provers) != 2 {
		t.Fatal(cfg, err)
	}
	for _, v := range []string{"", "unknown", "z3 auto"} {
		t.Setenv("PROVERS", v)
		if _, err := settings(); err == nil {
			t.Errorf("accepted %q", v)
		}
	}
	t.Setenv("PROVERS", "auto")
	t.Setenv("TIMEOUT", "0")
	if _, err := settings(); err == nil {
		t.Error("accepted timeout 0")
	}
}

func TestSuite(t *testing.T) {
	t.Chdir("../..")
	for negative, want := range map[bool]int{true: 12, false: 143} {
		list, err := selectModels(negative)
		if err != nil {
			t.Fatal(err)
		}
		total := 0
		for _, m := range list {
			for _, n := range m.goals {
				total += n
			}
		}
		if total != want {
			t.Errorf("got %d VC, want %d", total, want)
		}
	}
}

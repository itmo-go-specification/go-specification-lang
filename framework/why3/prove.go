// Package why3 runs the Why3 CLI for generated modules and handwritten suites.
package why3

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// ProveConfig configures `why3 prove`.
type ProveConfig struct {
	Why3      string   // why3 executable
	Provers   []string // e.g. z3, cvc5; a goal is proved if one of them proves it
	Timeout   int      // per-goal time limit in seconds
	Libraries []string
	NoSplit   bool
	Expected  map[string]int // optional inventory after transformation
	Overall   time.Duration  // limit for each why3 invocation
}

// GoalResult is the outcome of one verification condition.
type GoalResult struct {
	Goal         string   // e.g. insertionSort'vc
	Explanations []string // e.g. "loop invariant preservation"
	File         string   // as written in the location (relative to the .mlw directory)
	Line         int
	Column       int // 1-based
	Proved       bool
	Times        map[string]float64
	Answers      map[string]string // prover -> answer
}

// Why3's --json output: one object per goal.
type why3Goal struct {
	ProverResult struct {
		Status string   `json:"status"`
		Answer string   `json:"answer"`
		Time   *float64 `json:"time"`
	} `json:"prover-result"`
	Term struct {
		Explanations []string `json:"explanations"`
		GoalName     string   `json:"goal_name"`
		Loc          struct {
			File      string `json:"file-name"`
			StartLine int    `json:"start-line"`
			StartChar int    `json:"start-char"`
		} `json:"loc"`
	} `json:"term"`
}

// Prove runs Why3 on a module.
func Prove(ctx context.Context, cfg ProveConfig, mlwPath string) ([]GoalResult, error) {
	if len(cfg.Provers) == 0 {
		return nil, errors.New("no prover configured")
	}
	if cfg.Timeout <= 0 {
		return nil, errors.New("timeout must be positive")
	}
	var results []GoalResult
	for i, prover := range cfg.Provers {
		if strings.TrimSpace(prover) == "" || slices.Contains(cfg.Provers[:i], prover) {
			return nil, fmt.Errorf("empty or duplicate prover %q", prover)
		}
		goals, err := runWhy3(ctx, cfg, prover, mlwPath)
		if err != nil {
			return nil, err
		}
		if results == nil {
			results = make([]GoalResult, len(goals))
			for i, g := range goals {
				results[i] = GoalResult{
					Goal:         g.Term.GoalName,
					Explanations: g.Term.Explanations,
					File:         g.Term.Loc.File,
					Line:         g.Term.Loc.StartLine,
					Column:       g.Term.Loc.StartChar + 1,
					Times:        map[string]float64{},
					Answers:      map[string]string{},
				}
			}
		}
		if len(goals) != len(results) {
			return nil, fmt.Errorf("%s produced %d goals, expected %d", prover, len(goals), len(results))
		}
		for i, g := range goals {
			r := &results[i]
			if r.Goal != g.Term.GoalName || r.File != g.Term.Loc.File || r.Line != g.Term.Loc.StartLine || r.Column != g.Term.Loc.StartChar+1 || !slices.Equal(r.Explanations, g.Term.Explanations) {
				return nil, fmt.Errorf("%s: inconsistent goal at index %d (%s)", prover, i, r)
			}
			answer := g.ProverResult.Answer
			r.Times[prover] = *g.ProverResult.Time
			r.Answers[prover] = answer
			if answer == "Valid" {
				r.Proved = true
			}
		}
	}
	return results, nil
}

func runWhy3(ctx context.Context, cfg ProveConfig, prover, mlwPath string) ([]why3Goal, error) {
	if cfg.Overall > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, cfg.Overall)
		defer cancel()
	}
	dir := filepath.Dir(mlwPath)
	args := []string{"prove", "-P", prover}
	for _, lib := range cfg.Libraries {
		abs, err := filepath.Abs(lib)
		if err != nil {
			return nil, err
		}
		args = append(args, "-L", abs)
	}
	if !cfg.NoSplit {
		args = append(args, "-a", "split_vc")
	}
	args = append(args, "--json", "-t", fmt.Sprint(cfg.Timeout), filepath.Base(mlwPath))
	cmd := exec.CommandContext(ctx, cfg.Why3, args...)
	cmd.Dir = dir
	cmd.WaitDelay = 2 * time.Second
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	runErr := cmd.Run()

	if ctx.Err() != nil {
		return nil, fmt.Errorf("why3 (%s): %w", prover, ctx.Err())
	}
	raw := stdout.String()
	var exit *exec.ExitError
	if runErr != nil && (!errors.As(runErr, &exit) || exit.ExitCode() != 2) {
		return nil, fmt.Errorf("why3 (%s): %w: %s", prover, runErr, stderr.String()+raw)
	}
	counts := map[string]int{}
	unresolved := false
	var goals []why3Goal
	dec := json.NewDecoder(strings.NewReader(raw))
	for {
		var g why3Goal
		if err := dec.Decode(&g); err == io.EOF {
			break
		} else if err != nil {
			if runErr != nil {
				// typing errors etc. are printed as plain text
				return nil, fmt.Errorf("why3 (%s) failed: %v\n%s", prover, runErr, strings.TrimSpace(stderr.String()+"\n"+raw))
			}
			return nil, fmt.Errorf("why3 (%s): cannot parse output: %v\n%s", prover, err, stderr.String())
		}
		name, proof := g.Term.GoalName, g.ProverResult
		if name == "" || proof.Time == nil || *proof.Time < 0 || proof.Status == "" {
			return nil, fmt.Errorf("why3 (%s): incomplete goal %q", prover, name)
		}
		switch {
		case proof.Answer == "Valid":
			if proof.Status != "exited with status 0" {
				return nil, fmt.Errorf("%s: invalid solver status %q", name, proof.Status)
			}
		case proof.Answer == "Timeout", strings.HasPrefix(proof.Answer, "Unknown"):
			unresolved = true
			g.ProverResult.Answer = strings.Join(strings.Fields(proof.Answer), " ")
		default:
			return nil, fmt.Errorf("why3 (%s) %s: unexpected solver answer %q (%s)", prover, name, proof.Answer, proof.Status)
		}
		counts[name]++
		goals = append(goals, g)
	}
	if len(goals) == 0 || runErr != nil && !unresolved {
		return nil, fmt.Errorf("why3 (%s): %d goals, unexpected result (%v): %s", prover, len(goals), runErr, stderr.String())
	}
	if cfg.Expected != nil && !maps.Equal(cfg.Expected, counts) {
		return nil, fmt.Errorf("%s: VC inventory mismatch: got %v, want %v", mlwPath, counts, cfg.Expected)
	}
	return goals, nil
}

func (g GoalResult) String() string {
	return fmt.Sprintf("%s:%d:%d: %s (%s)", g.File, g.Line, g.Column, strings.Join(g.Explanations, ", "), g.Goal)
}

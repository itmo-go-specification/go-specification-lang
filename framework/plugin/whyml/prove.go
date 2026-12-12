package whyml

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// ProveConfig configures `why3 prove`.
type ProveConfig struct {
	Why3    string        // why3 executable
	Provers []string      // e.g. z3, cvc5; a goal is proved if one of them proves it
	Timeout int           // per-goal time limit in seconds
	Overall time.Duration // limit for each why3 invocation
}

// GoalResult is the outcome of one verification condition.
type GoalResult struct {
	Goal         string   // e.g. insertionSort'vc
	Explanations []string // e.g. "loop invariant preservation"
	File         string   // as written in the location (relative to the .mlw directory)
	Line         int
	Column       int // 1-based
	Proved       bool
	Answers      map[string]string // prover -> answer
}

// Why3's --json output: one object per goal.
type why3Goal struct {
	ProverResult struct {
		Answer string  `json:"answer"`
		Time   float64 `json:"time"`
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
	var results []GoalResult
	for _, prover := range cfg.Provers {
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
					Answers:      map[string]string{},
				}
			}
		}
		if len(goals) != len(results) {
			return nil, fmt.Errorf("%s produced %d goals, expected %d", prover, len(goals), len(results))
		}
		for i, g := range goals {
			answer := strings.TrimSpace(strings.SplitN(g.ProverResult.Answer, "\n", 2)[0])
			results[i].Answers[prover] = answer
			if answer == "Valid" {
				results[i].Proved = true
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
	args := []string{"prove", "-P", prover, "-a", "split_vc", "--json",
		"-t", fmt.Sprint(cfg.Timeout), filepath.Base(mlwPath)}
	cmd := exec.CommandContext(ctx, cfg.Why3, args...)
	cmd.Dir = dir
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	runErr := cmd.Run()

	raw := stdout.String()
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
		goals = append(goals, g)
	}
	if len(goals) == 0 && runErr != nil {
		// typing errors etc.
		return nil, fmt.Errorf("why3 (%s) failed: %v\n%s", prover, runErr, strings.TrimSpace(stderr.String()+"\n"+raw))
	}
	return goals, nil
}

func (g GoalResult) String() string {
	return fmt.Sprintf("%s:%d:%d: %s (%s)", g.File, g.Line, g.Column, strings.Join(g.Explanations, ", "), g.Goal)
}

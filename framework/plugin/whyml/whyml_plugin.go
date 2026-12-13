package whyml

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"gpma/framework/data"
	"gpma/framework/errors"
	"gpma/framework/plugin"
)

func init() {
	plugin.Register("whyml", func() plugin.Plugin {
		return NewWhyMLPlugin()
	})
}

// WhyMLPlugin translates a Go file to WhyML and optionally proves it with
// Why3. It does not modify the Go AST.
//
// Configuration (--plugin-config whyml:key:value;key:value):
//
//	output    path of the generated .mlw file (default: next to the source)
//	prove     run why3 prove (default false)
//	provers   comma-separated provers (default "z3,cvc5")
//	timeout   per-goal time limit in seconds (default 10)
//	why3      why3 executable (default "why3")
type WhyMLPlugin struct {
	output string
	prove  bool
	prover ProveConfig
}

func NewWhyMLPlugin() *WhyMLPlugin {
	return &WhyMLPlugin{
		prover: ProveConfig{
			Why3:    "why3",
			Provers: []string{"z3", "cvc5"},
			Timeout: 10,
			Overall: 10 * time.Minute,
		},
	}
}

func (p *WhyMLPlugin) Name() string { return "whyml" }

func (p *WhyMLPlugin) Configure(params map[string]interface{}) error {
	str := func(v interface{}) string { return strings.TrimSpace(fmt.Sprint(v)) }
	for key, v := range params {
		switch key {
		case "output":
			p.output = str(v)
		case "prove":
			b, err := strconv.ParseBool(str(v))
			if err != nil {
				return fmt.Errorf("prove: must be a boolean")
			}
			p.prove = b
		case "provers", "prover":
			p.prover.Provers = nil
			for _, s := range strings.Split(str(v), ",") {
				if s = strings.TrimSpace(s); s != "" {
					p.prover.Provers = append(p.prover.Provers, s)
				}
			}
		case "timeout":
			n, err := strconv.Atoi(str(v))
			if err != nil || n <= 0 {
				return fmt.Errorf("timeout: must be a positive number of seconds")
			}
			p.prover.Timeout = n
		case "why3":
			p.prover.Why3 = str(v)
		default:
			return fmt.Errorf("unknown parameter %q", key)
		}
	}
	return nil
}

func (p *WhyMLPlugin) Process(astData *data.ASTData) *plugin.PluginResult {
	result := plugin.NewPluginResult()
	source := astData.FileSet.File(astData.File.Pos()).Name()

	output := p.output
	if output == "" {
		output = strings.TrimSuffix(source, filepath.Ext(source)) + ".mlw"
	}
	outDir, err := filepath.Abs(filepath.Dir(output))
	if err != nil {
		return result.WithFatalError(err)
	}
	// Why3 resolves locations relative to the .mlw file.
	srcPath := source
	if abs, err := filepath.Abs(source); err == nil {
		if rel, err := filepath.Rel(outDir, abs); err == nil {
			srcPath = rel
		} else {
			srcPath = abs
		}
	}

	tr, err := Translate(astData, Options{SourcePath: srcPath})
	if err != nil {
		return result.WithFatalError(err)
	}

	var errs []*errors.Error
	for _, d := range tr.Diagnostics {
		sev := errors.SeverityCritical
		if d.Warning {
			sev = errors.SeverityWarning
		}
		file := d.Pos.Filename
		if file == "" {
			file = source
		}
		errs = append(errs, &errors.Error{
			Position: errors.Position{File: file, Line: max(d.Pos.Line, 1), Column: max(d.Pos.Column, 1)},
			Message:  d.Message,
			Severity: sev,
			Source:   p.Name(),
		})
	}

	if err := os.MkdirAll(outDir, 0o755); err != nil {
		return result.WithFatalError(err)
	}
	if err := os.WriteFile(output, []byte(tr.Module), 0o644); err != nil {
		return result.WithFatalError(err)
	}
	errs = append(errs, p.info(source, "WhyML written to "+output))

	if p.prove {
		goals, err := Prove(context.Background(), p.prover, output)
		if err != nil {
			errs = append(errs, &errors.Error{
				Position: errors.Position{File: source, Line: 1, Column: 1},
				Message:  err.Error(),
				Severity: errors.SeverityCritical,
				Source:   p.Name(),
			})
		} else {
			errs = append(errs, p.goalErrors(goals, source, outDir)...)
		}
	}
	return result.WithErrors(errs)
}

func (p *WhyMLPlugin) info(file, msg string) *errors.Error {
	return &errors.Error{
		Position: errors.Position{File: file, Line: 1, Column: 1},
		Message:  msg,
		Severity: errors.SeverityInfo,
		Source:   p.Name(),
	}
}

// goalErrors reports unproved goals at their Go source position.
func (p *WhyMLPlugin) goalErrors(goals []GoalResult, source, outDir string) []*errors.Error {
	var errs []*errors.Error
	proved := 0
	for _, g := range goals {
		if g.Proved {
			proved++
			continue
		}
		file := g.File
		if !filepath.IsAbs(file) {
			file = filepath.Join(outDir, file)
		}
		if cwd, err := os.Getwd(); err == nil {
			if rel, err := filepath.Rel(cwd, file); err == nil {
				file = rel
			}
		}
		var answers []string
		for _, prover := range p.prover.Provers {
			answers = append(answers, prover+": "+g.Answers[prover])
		}
		errs = append(errs, &errors.Error{
			Position: errors.Position{File: file, Line: max(g.Line, 1), Column: max(g.Column, 1)},
			Message:  fmt.Sprintf("not proved: %s in %s (%s)", strings.Join(g.Explanations, ", "), g.Goal, strings.Join(answers, ", ")),
			Severity: errors.SeverityCritical,
			Source:   p.Name(),
		})
	}
	errs = append(errs, p.info(source, fmt.Sprintf("why3: %d of %d verification conditions proved", proved, len(goals))))
	return errs
}

package whyml

import (
	"context"
	stderrors "errors"
	"fmt"
	"go/ast"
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
//	entry     closed concurrent entry to verify in isolation
//	workers   comma-separated sibling .go files for additional workers
//	core      override automatic discovery of channel.mlw and progress.mlw
//	diagram   emit a Mermaid .mmd alongside concurrent modules (default false)
//	strict    fail on entries requiring manual verification (default false)
//	output    path of the generated .mlw file (default: next to the source)
//	prove     run why3 prove (default false for file, true for package)
//	provers   comma-separated provers (default "z3,cvc5")
//	timeout   per-goal time limit in seconds (default 10)
//	why3      why3 executable (default "why3")
type WhyMLPlugin struct {
	workers  []string
	entry    string
	core     string
	output   string
	prove    bool
	proveSet bool
	diagram  bool
	strict   bool
	prover   ProveConfig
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
		case "entry":
			p.entry = str(v)
		case "workers":
			p.workers = strings.Split(str(v), ",")
			for i, name := range p.workers {
				p.workers[i] = strings.TrimSpace(name)
			}
		case "core":
			p.core = str(v)
		case "output":
			p.output = str(v)
		case "prove", "diagram", "strict":
			b, err := strconv.ParseBool(str(v))
			if err != nil {
				return fmt.Errorf("%s: must be a boolean", key)
			}
			switch key {
			case "diagram":
				p.diagram = b
			case "strict":
				p.strict = b
			case "prove":
				p.prove, p.proveSet = b, true
			}
		case "provers", "prover":
			p.prover.Provers = nil
			for _, s := range strings.Split(str(v), ",") {
				if s = strings.TrimSpace(s); s != "" {
					p.prover.Provers = append(p.prover.Provers, s)
				}
			}
			if len(p.prover.Provers) == 0 {
				return fmt.Errorf("provers cannot be empty")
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

func (p *WhyMLPlugin) Process(src *data.ASTData) *plugin.PluginResult {
	source := sourceName(src)
	pkg, err := loadSources(filepath.Dir(source), src, p.workers)
	if err != nil {
		return plugin.NewPluginResult().WithFatalError(err)
	}
	output := p.output
	if output == "" {
		output = strings.TrimSuffix(source, filepath.Ext(source)) + ".mlw"
	}
	result, _ := p.runModule(pkg, src, p.entry, output, false)
	return result
}

// ProcessPackage translates each closed entry separately. An invalid entry
// does not suppress diagnostics or proofs for the other entries.
func (p WhyMLPlugin) ProcessPackage(dir, out string) *plugin.PluginResult {
	result := plugin.NewPluginResult()
	if p.entry != "" || len(p.workers) > 0 || p.output != "" {
		return result.WithFatalError(fmt.Errorf("package discovers entries and workers; use the output directory argument instead of entry, workers or output"))
	}
	if !p.proveSet {
		p.prove = true
	}
	if out == "" {
		out = filepath.Join(dir, "whyml-out")
	}
	pkg, err := loadSources(dir, nil, nil)
	if err != nil {
		return result.WithFatalError(err)
	}
	var passed, skipped, failed int
	for _, src := range pkg.files {
		for _, decl := range src.File.Decls {
			f, ok := decl.(*ast.FuncDecl)
			if !ok || !isEntry(f, pkg.info) {
				continue
			}
			name := f.Name.Name
			r, skip := p.runModule(pkg, src, name, filepath.Join(out, name+".mlw"), true)
			for _, d := range r.Errors {
				d.Message = name + ": " + d.Message
			}
			result.WithErrors(r.Errors)
			if r.FatalError != nil {
				result.WithErrors([]*errors.Error{p.diagnostic(sourceName(src), name+": "+r.FatalError.Error(), errors.SeverityCritical)})
			}
			switch {
			case r.HasCriticalErrors():
				failed++
			case skip:
				skipped++
			default:
				passed++
			}
		}
	}
	verb := "translated"
	if p.prove {
		verb = "proved"
	}
	result.WithErrors([]*errors.Error{p.info(dir, fmt.Sprintf("protocol entries: %d %s, %d skipped, %d failed", passed, verb, skipped, failed))})
	if passed == 0 && failed == 0 {
		result.WithErrors([]*errors.Error{p.diagnostic(dir, "no supported concurrent entries", errors.SeverityCritical)})
	}
	return result
}

func (p *WhyMLPlugin) runModule(pkg *sourcePackage, src *data.ASTData, entry, output string, batch bool) (*plugin.PluginResult, bool) {
	result := plugin.NewPluginResult()
	if filepath.Ext(output) == ".go" || filepath.Ext(output) == ".mmd" {
		return result.WithFatalError(fmt.Errorf("invalid WhyML output %q", output)), false
	}
	source := sourceName(src)
	outDir, err := filepath.Abs(filepath.Dir(output))
	if err != nil {
		return result.WithFatalError(err), false
	}
	srcPath, err := filepath.Abs(source)
	if err != nil {
		return result.WithFatalError(err), false
	}
	if rel, err := filepath.Rel(outDir, srcPath); err == nil {
		srcPath = rel
	}
	tr := pkg.translate(src, Options{SourcePath: srcPath, Entry: entry, Diagram: p.diagram})
	skipped := false
	for _, d := range tr.Diagnostics {
		sev := errors.SeverityCritical
		if d.Warning {
			sev = errors.SeverityWarning
		}
		if d.Manual && !p.strict && (batch || entry == "" && len(tr.Entries) > 0) {
			sev = errors.SeverityWarning
			d.Message = "skipped: " + d.Message
			skipped = true
		}
		file := d.Pos.Filename
		if file == "" {
			file = source
		}
		diag := p.diagnostic(file, d.Message, sev)
		diag.Position.Line, diag.Position.Column = max(d.Pos.Line, 1), max(d.Pos.Column, 1)
		result.Errors = append(result.Errors, diag)
	}
	if result.HasCriticalErrors() || batch && skipped {
		return result, skipped
	}
	cfg := p.prover
	if tr.UsesChannels {
		result.Errors = append(result.Errors, p.info(source, "protocol entries: "+strings.Join(tr.Entries, ", ")))
		if p.prove {
			core, err := findCore(p.core, source)
			if err != nil {
				return result.WithFatalError(err), false
			}
			cfg.Libraries = []string{core}
			result.Errors = append(result.Errors, p.info(source, "WhyML core: "+core))
		}
	}
	if err := os.MkdirAll(outDir, 0755); err != nil {
		return result.WithFatalError(err), false
	}
	if err := writeArtifact(output, tr.Module); err != nil {
		return result.WithFatalError(err), false
	}
	result.Errors = append(result.Errors, p.info(source, "WhyML written to "+output))
	if tr.Mermaid != "" {
		path := strings.TrimSuffix(output, filepath.Ext(output)) + ".mmd"
		if err := writeArtifact(path, tr.Mermaid); err != nil {
			return result.WithFatalError(err), false
		}
		result.Errors = append(result.Errors, p.info(source, "Mermaid written to "+path))
	}
	if p.prove {
		goals, err := Prove(context.Background(), cfg, output)
		if err != nil {
			result.Errors = append(result.Errors, p.diagnostic(source, err.Error(), errors.SeverityCritical))
		} else {
			result.WithErrors(p.goalErrors(goals, source, outDir))
		}
	}
	return result, false
}

// Replace artifacts atomically, without following an existing output symlink.
func writeArtifact(path, body string) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), ".whyml-*")
	if err != nil {
		return err
	}
	_, err = tmp.WriteString(body)
	err = stderrors.Join(err, tmp.Close())
	if err == nil {
		err = os.Rename(tmp.Name(), path)
	}
	if err != nil {
		return stderrors.Join(err, os.Remove(tmp.Name()))
	}
	return nil
}

func (p *WhyMLPlugin) info(file, msg string) *errors.Error {
	return p.diagnostic(file, msg, errors.SeverityInfo)
}

func (p *WhyMLPlugin) diagnostic(file, msg string, sev errors.Severity) *errors.Error {
	return &errors.Error{
		Position: errors.Position{File: file, Line: 1, Column: 1},
		Message:  msg,
		Severity: sev,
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

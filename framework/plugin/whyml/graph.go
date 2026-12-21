package whyml

import (
	"fmt"
	"go/ast"
	"path/filepath"
	"strings"
)

// recordGraph uses the same process instances, endpoints and completed
// transfers as the emitted WhyML. Go identifiers are safe in quoted labels.
func (p *protocol) recordGraph() {
	g := &p.graph
	if g.Len() == 0 {
		g.WriteString("flowchart LR\n")
	}
	entry := p.processes[0].name
	prefix := fmt.Sprintf("s%d", len(p.entries))
	fmt.Fprintf(g, "  subgraph %s[\"%s\"]\n", prefix, entry)
	for _, proc := range p.processes {
		fmt.Fprintf(g, "    %sp%d[\"P%d %s\"]\n", prefix, proc.id, proc.id, proc.name)
		if proc.parent != nil {
			fmt.Fprintf(g, "    %sp%d -.->|go L%d| %sp%d\n", prefix, proc.parent.id, p.fset.Position(proc.spawn.Pos()).Line, prefix, proc.id)
		}
	}
	for _, w := range p.wires {
		fmt.Fprintf(g, "    %sp%d -->|\"%s C%d x%d\"| %sp%d\n", prefix, w.writer.id, w.name, w.id, w.exchanges, prefix, w.reader.id)
	}
	g.WriteString("  end\n")
}

func (p *protocol) site(n ast.Node) string {
	pos := p.fset.Position(n.Pos())
	return fmt.Sprintf("%s:%d:%d", filepath.Base(pos.Filename), pos.Line, pos.Column)
}

// At a fixed point every active nonempty queue starts with a communication.
// A child not yet started depends on its parent's go statement.
func (p *protocol) waitChain(proc *process) string {
	seen := map[*process]bool{}
	var path []string
	for {
		label := fmt.Sprintf("P%d %s", proc.id, proc.name)
		if seen[proc] {
			path = append(path, label+" (cycle)")
			break
		}
		seen[proc] = true
		if !proc.started {
			path = append(path, label+" waiting for go at "+p.site(proc.spawn))
			proc = proc.parent
			continue
		}
		if len(proc.queue) == 0 {
			path = append(path, label+" (finished)")
			break
		}
		op := proc.queue[0]
		w := op.channel
		action, partner := "receive", w.writer
		if op.send {
			action, partner = "send", w.reader
		}
		path = append(path, fmt.Sprintf("%s %s %s[C%d] at %s", label, action, w.name, w.id, p.site(op.at)))
		if partner == nil || partner == proc {
			path = append(path, fmt.Sprintf("%s declared at %s needs distinct sender and receiver", w.name, p.site(w.origin)))
			break
		}
		proc = partner
	}
	return strings.Join(path, " -> ")
}

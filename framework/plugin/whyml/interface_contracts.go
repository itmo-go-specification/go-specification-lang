package whyml

import (
	"go/ast"
	"go/token"
	"go/types"

	specir "gpma/framework/gosl/ir"
)

type interfaceContract struct {
	name string
	sig  *types.Signature
	spec *specir.FuncContract
}

func (t *translator) collectInterfaceContracts() {
	t.inheritedContracts = make(map[*types.Func][]interfaceContract)
	if len(t.astData.InterfaceContracts) == 0 || t.opts.Entry != "" {
		return
	}
	for _, decl := range t.astData.File.Decls {
		group, ok := decl.(*ast.GenDecl)
		if !ok || group.Tok != token.TYPE {
			continue
		}
		for _, raw := range group.Specs {
			ts := raw.(*ast.TypeSpec)
			iface, ok := ts.Type.(*ast.InterfaceType)
			if !ok {
				continue
			}
			typ := t.typeOf(iface).Underlying().(*types.Interface)
			for _, field := range iface.Methods.List {
				contracts := t.astData.InterfaceContracts[field]
				if len(contracts) == 0 {
					continue
				}
				m := t.info.Defs[field.Names[0]].(*types.Func)
				name := ts.Name.Name + "." + m.Name()
				sig := m.Type().(*types.Signature)
				if !supportedInterfaceSignature(sig) || !typ.IsMethodSet() {
					t.diags = append(t.diags, Diagnostic{Pos: t.fset.Position(field.Pos()),
						Message: "unsupported interface contract signature " + name})
					continue
				}
				for _, spec := range contracts {
					c := interfaceContract{name: name, sig: sig, spec: spec}
					if !t.validateInterfaceContract(c) {
						continue
					}
					for _, v := range t.variants {
						if types.Implements(v.typ, typ) {
							impl := types.NewMethodSet(v.typ).Lookup(m.Pkg(), m.Name()).Obj().(*types.Func)
							t.inheritedContracts[impl] = append(t.inheritedContracts[impl], c)
						}
					}
				}
			}
		}
	}
}

func supportedInterfaceSignature(sig *types.Signature) bool {
	if sig.Variadic() || sig.Results().Len() != 1 || !types.Identical(sig.Results().At(0).Type(), types.Typ[types.Int]) {
		return false
	}
	for p := range sig.Params().Variables() {
		if !types.Identical(p.Type(), types.Typ[types.Int]) {
			return false
		}
	}
	return true
}

// Use the interface's names with the implementation's WhyML binders.
func (t *translator) interfaceClauses(c interfaceContract, params []*varInfo, result string) []string {
	entry := &scope{names: make(map[string]*varInfo)}
	for i := range c.sig.Params().Len() {
		p := c.sig.Params().At(i)
		if name := p.Name(); name != "" && name != "_" {
			entry.names[name] = params[i]
		}
	}
	post := &scope{parent: entry, names: make(map[string]*varInfo)}
	r := c.sig.Results().At(0)
	if name := r.Name(); name != "" && name != "_" {
		post.names[name] = &varInfo{name: result, typ: r.Type()}
	}
	preCtx := &specCtx{scope: entry}
	postCtx := &specCtx{scope: post, post: true, entryScope: entry, results: []string{result}, resTypes: []types.Type{r.Type()}}
	var clauses []string
	for _, p := range c.spec.Requires {
		clauses = append(clauses, "requires { "+t.clause("requires "+c.name, p, preCtx)+" }")
	}
	for _, p := range c.spec.Ensures {
		clauses = append(clauses, "ensures { "+t.clause("ensures "+c.name, p, postCtx)+" }")
	}
	return clauses
}

// Diagnose malformed predicates even when an interface has no local implementation.
func (t *translator) validateInterfaceContract(c interfaceContract) (valid bool) {
	defer func() {
		if r := recover(); r != nil {
			err, ok := r.(unsupportedError)
			if !ok {
				panic(r)
			}
			t.diags = append(t.diags, Diagnostic{Pos: t.fset.Position(err.pos), Message: err.msg + " (" + c.name + ")"})
		}
	}()
	params := make([]*varInfo, c.sig.Params().Len())
	for i := range c.sig.Params().Len() {
		p := c.sig.Params().At(i)
		params[i] = &varInfo{name: lident(p.Name()), typ: p.Type()}
	}
	t.interfaceClauses(c, params, "result")
	return true
}

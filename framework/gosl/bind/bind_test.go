package bind

import (
	"go/ast"
	goparser "go/parser"
	"go/token"
	"path/filepath"
	"testing"

	"gpma/framework/data"
	"gpma/framework/gosl/front"
	"gpma/framework/parser"
)

func TestBindStatementContracts(t *testing.T) {
	const src = `package p
func G() {}
func F(x int) {
    x++
    /*@ requires x >= 0; ensures x >= 0; */
    var q = 1
    /*@ behavior positive: assumes q > 0; ensures q == 1; */
    G()
    _ = q
}
/*@ requires x > 0; */
func H(x int) {}
`
	fset := token.NewFileSet()
	file, err := goparser.ParseFile(fset, "input.go", src, goparser.ParseComments)
	if err != nil {
		t.Fatal(err)
	}
	spec, err := front.BuildSpecModule(front.CollectRawBlocks(fset, file, "input.go"))
	if err != nil {
		t.Fatal(err)
	}
	if len(spec.FuncContracts) != 1 || len(spec.StatementContracts) != 2 {
		t.Fatalf("unexpected contract classification: %+v", spec)
	}
	bound, err := Bind(data.NewASTData(file, fset, "input.go"), spec)
	if err != nil {
		t.Fatal(err)
	}
	stmts := file.Decls[1].(*ast.FuncDecl).Body.List
	for i, contract := range spec.StatementContracts {
		info := bound.TryGetNodeInfo(stmts[i+1])
		if info == nil || len(info.StatementContracts) != 1 || info.StatementContracts[0] != contract {
			t.Errorf("missing contract on %T", stmts[i+1])
		}
	}
}

func TestBindFuncContracts(t *testing.T) {
	sourcesDir := "../../test/notation/contracts"

	filename := "count.go"
	t.Run(filename, func(t *testing.T) {
		p := parser.NewParser()
		astData, err := p.ParseFile(filepath.Join(sourcesDir, filename))

		if err != nil {
			t.Fatalf("Failed to parse file %s: %v", filename, err)
		}

		if astData.File == nil {
			t.Errorf("Parsed file is nil for %s", filename)
		}

		if astData.FileSet == nil {
			t.Errorf("FileSet is nil for %s", filename)
		}

		blocks := front.CollectRawBlocks(astData.FileSet, astData.File, astData.FileSet.File(astData.File.Pos()).Name())
		spec, _ := front.BuildSpecModule(blocks)

		astData, err = Bind(astData, spec)

		if err != nil {
			t.Fatalf("Failed to bind spec modules in file %s: %v", filename, err)
		}

		ast.Inspect(astData.File, func(n ast.Node) bool {
			if funcDecl, ok := n.(*ast.FuncDecl); ok {
				if astData.NodeInfo[funcDecl] == nil {
					t.Fatalf("Failed to bind spec for func %s", funcDecl.Name)
				}
			}
			return true
		})
	})

	filename = "count_after_var.go"
	t.Run(filename, func(t *testing.T) {
		p := parser.NewParser()
		astData, err := p.ParseFile(filepath.Join(sourcesDir, filename))

		if err != nil {
			t.Fatalf("Failed to parse file %s: %v", filename, err)
		}

		if astData.File == nil {
			t.Errorf("Parsed file is nil for %s", filename)
		}

		if astData.FileSet == nil {
			t.Errorf("FileSet is nil for %s", filename)
		}

		blocks := front.CollectRawBlocks(astData.FileSet, astData.File, astData.FileSet.File(astData.File.Pos()).Name())
		spec, _ := front.BuildSpecModule(blocks)

		_, err = Bind(astData, spec)

		if err == nil {
			t.Fatalf("Binded invalid spec modules in file %s", filename)
		}
	})
}

func TestBindLoopSpecs(t *testing.T) {
	sourcesDir := "../../test/notation/contracts"

	filename := "lower_bound.go"
	t.Run(filename, func(t *testing.T) {
		p := parser.NewParser()
		astData, err := p.ParseFile(filepath.Join(sourcesDir, filename))

		if err != nil {
			t.Fatalf("Failed to parse file %s: %v", filename, err)
		}

		if astData.File == nil {
			t.Errorf("Parsed file is nil for %s", filename)
		}

		if astData.FileSet == nil {
			t.Errorf("FileSet is nil for %s", filename)
		}

		blocks := front.CollectRawBlocks(astData.FileSet, astData.File, astData.FileSet.File(astData.File.Pos()).Name())
		spec, _ := front.BuildSpecModule(blocks)

		astData, err = Bind(astData, spec)

		if err != nil {
			t.Fatalf("Failed to bind spec modules in file %s: %v", filename, err)
		}

		ast.Inspect(astData.File, func(n ast.Node) bool {
			if forStmt, ok := n.(*ast.ForStmt); ok {
				if astData.NodeInfo[forStmt] == nil {
					t.Fatal("Failed to bind spec for loop at", forStmt.For)
				}
			}
			return true
		})
	})

	filename = "lower_bound_after_var.go"
	t.Run(filename, func(t *testing.T) {
		p := parser.NewParser()
		astData, err := p.ParseFile(filepath.Join(sourcesDir, filename))

		if err != nil {
			t.Fatalf("Failed to parse file %s: %v", filename, err)
		}

		if astData.File == nil {
			t.Errorf("Parsed file is nil for %s", filename)
		}

		if astData.FileSet == nil {
			t.Errorf("FileSet is nil for %s", filename)
		}

		blocks := front.CollectRawBlocks(astData.FileSet, astData.File, astData.FileSet.File(astData.File.Pos()).Name())
		spec, _ := front.BuildSpecModule(blocks)

		_, err = Bind(astData, spec)
		if err == nil {
			t.Fatalf("Binded invalid spec modules in file %s", filename)
		}
	})
}

func TestBindAssertSpecs(t *testing.T) {
	sourcesDir := "../../test/notation/assertions"

	filename := "abs_diff.go"
	t.Run(filename, func(t *testing.T) {
		p := parser.NewParser()
		astData, err := p.ParseFile(filepath.Join(sourcesDir, filename))

		if err != nil {
			t.Fatalf("Failed to parse file %s: %v", filename, err)
		}

		if astData.File == nil {
			t.Errorf("Parsed file is nil for %s", filename)
		}

		if astData.FileSet == nil {
			t.Errorf("FileSet is nil for %s", filename)
		}

		blocks := front.CollectRawBlocks(astData.FileSet, astData.File, astData.FileSet.File(astData.File.Pos()).Name())
		spec, _ := front.BuildSpecModule(blocks)

		astData, err = Bind(astData, spec)
		if err != nil {
			t.Fatalf("Failed to bind spec modules in file %s: %v", filename, err)
		}

		ast.Inspect(astData.File, func(n ast.Node) bool {
			if ifStmt, ok := n.(*ast.IfStmt); ok {
				if astData.NodeInfo[ifStmt] == nil {
					t.Fatal("Failed to bind spec for assert at", ifStmt.If)
				}
			}
			return true
		})
	})
}

package whyml

import (
	"fmt"
	"go/ast"
	"go/build"
	"go/importer"
	"go/parser"
	"go/token"
	"go/types"
	"os"
	"path/filepath"
	"strings"

	"gpma/framework/data"
	"gpma/framework/gosl/bind"
	"gpma/framework/gosl/front"
)

// A package shares one file set and one go/types identity space. Specifications
// keep their per-file offsets. Worker bodies can refer to workers in other files.
type sourcePackage struct {
	files   []*data.ASTData
	info    *types.Info
	workers map[*types.Func]*funcDecl
	nodes   map[ast.Node]*data.AdditionalInfo
}

func sourceName(d *data.ASTData) string { return d.FileSet.File(d.File.Pos()).Name() }

func hasCommunication(n ast.Node) bool {
	found := false
	ast.Inspect(n, func(n ast.Node) bool {
		switch v := n.(type) {
		case *ast.GoStmt, *ast.ChanType, *ast.SendStmt, *ast.SelectStmt:
			found = true
		case *ast.UnaryExpr:
			found = found || v.Op == token.ARROW
		}
		return !found
	})
	return found
}

func isEntry(f *ast.FuncDecl, info *types.Info) bool {
	return f.Body != nil && f.Recv == nil && hasCommunication(f.Body) && !hasChannelParam(info.Defs[f.Name].(*types.Func))
}

func sourceFiles(dir string) ([]string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var names []string
	for _, e := range entries {
		name := e.Name()
		if e.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		match, err := build.Default.MatchFile(dir, name)
		if err != nil {
			return nil, err
		}
		if match {
			names = append(names, name)
		}
	}
	return names, nil
}

func readSource(fset *token.FileSet, path string, packageName string, explicitWorker bool) (*data.ASTData, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	if packageName != "" {
		header, err := parser.ParseFile(token.NewFileSet(), path, raw, parser.PackageClauseOnly)
		if err != nil {
			return nil, err
		}
		if header.Name.Name != packageName {
			return nil, nil
		}
	}
	file, err := parser.ParseFile(fset, path, raw, parser.ParseComments)
	if err != nil {
		return nil, err
	}
	blocks := front.CollectRawBlocks(fset, file, path)
	if explicitWorker && len(blocks) > 0 {
		return nil, fmt.Errorf("%s: additional worker files must not have specifications", path)
	}
	spec, err := front.BuildSpecModule(blocks)
	if err != nil {
		return nil, err
	}
	return bind.Bind(data.NewASTData(file, fset, string(raw)), spec)
}

// loadSources preserves an already bound AST supplied by the framework.
// With no root it reads one buildable package in directory order.
func loadSources(dir string, root *data.ASTData, workers []string) (*sourcePackage, error) {
	pkg := &sourcePackage{workers: map[*types.Func]*funcDecl{}, nodes: map[ast.Node]*data.AdditionalInfo{}}
	fset := token.NewFileSet()
	var rootName string
	if root != nil {
		pkg.files = append(pkg.files, root)
		fset = root.FileSet
		rootName = filepath.Base(sourceName(root))
	}
	explicit := len(workers) > 0
	if !explicit && (root == nil || sourceName(root) != "" && hasCommunication(root.File)) {
		var err error
		workers, err = sourceFiles(dir)
		if err != nil {
			return nil, err
		}
	}
	var packageName string
	if root != nil && !explicit {
		packageName = root.File.Name.Name
	}
	for _, name := range workers {
		if name != filepath.Base(name) || filepath.Ext(name) != ".go" {
			return nil, fmt.Errorf("workers must be sibling .go filenames, got %q", name)
		}
		if name == rootName && !explicit {
			continue
		}
		path := filepath.Join(dir, name)
		file, err := readSource(fset, path, packageName, explicit)
		if err != nil {
			return nil, err
		}
		if file == nil {
			continue
		}
		pkg.files = append(pkg.files, file)
	}
	if len(pkg.files) == 0 {
		return nil, fmt.Errorf("no active Go source files in %s", dir)
	}
	var files []*ast.File
	for _, src := range pkg.files {
		files = append(files, src.File)
		for n, binding := range src.NodeInfo {
			pkg.nodes[n] = binding
		}
	}
	pkg.info = &types.Info{
		Types:      map[ast.Expr]types.TypeAndValue{},
		Defs:       map[*ast.Ident]types.Object{},
		Uses:       map[*ast.Ident]types.Object{},
		Implicits:  map[ast.Node]types.Object{},
		Selections: map[*ast.SelectorExpr]*types.Selection{},
		Scopes:     map[ast.Node]*types.Scope{},
	}
	conf := types.Config{Importer: importer.ForCompiler(fset, "source", nil), Sizes: types.SizesFor("gc", build.Default.GOARCH)}
	if _, err := conf.Check(files[0].Name.Name, fset, files, pkg.info); err != nil {
		return nil, fmt.Errorf("type checking failed: %w", err)
	}
	for _, file := range files {
		for _, decl := range file.Decls {
			f, ok := decl.(*ast.FuncDecl)
			if !ok || f.Body == nil || f.Recv != nil {
				continue
			}
			obj := pkg.info.Defs[f.Name].(*types.Func)
			if hasChannelParam(obj) {
				pkg.workers[obj] = &funcDecl{decl: f, obj: obj}
			}
		}
	}
	return pkg, nil
}

package front

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	specir "gpma/framework/gosl/ir"

	"github.com/antlr4-go/antlr/v4"

	acsl "gpma/framework/gosl/front/generated/grammar/acsl"

	log "github.com/sirupsen/logrus"
)

type acslErrorListener struct {
	*antlr.DefaultErrorListener
	err error
}

func (l *acslErrorListener) SyntaxError(_ antlr.Recognizer, _ interface{}, line, column int, msg string, _ antlr.RecognitionException) {
	if l.err == nil {
		l.err = fmt.Errorf("line %d:%d: %s", line, column, msg)
	}
}

func buildSpecModuleACSL_ANTLR(spec *specir.SpecModule, blocks []RawSpecBlock) (*specir.SpecModule, error) {
	if spec == nil {
		spec = &specir.SpecModule{}
	}
	if spec.LogicDecls == nil {
		spec.LogicDecls = make(map[string]*specir.LogicDecl)
	}

	for i, block := range blocks {
		// log.Debug("i=", i, "block:", v.Text, "Start:", v.Start, "End:", v.End)
		log.Debug("---------- Build SpecModule ----------")

		text := block.Text
		if strings.HasPrefix(text, "//") && !strings.HasSuffix(text, "\n") && !strings.HasSuffix(text, "\r") {
			text += "\n"
		}

		input := antlr.NewInputStream(text)
		lexer := acsl.NewACSLLexer(input)

		parseErrors := &acslErrorListener{
			DefaultErrorListener: antlr.NewDefaultErrorListener(),
		}
		lexer.RemoveErrorListeners()
		lexer.AddErrorListener(parseErrors)

		tokens := antlr.NewCommonTokenStream(lexer, antlr.TokenDefaultChannel)
		parser := acsl.NewACSLParser(tokens)
		parser.BuildParseTrees = true
		parser.RemoveErrorListeners()
		parser.AddErrorListener(parseErrors)

		var tree antlr.ParseTree
		if block.InFunction {
			tree = parser.Acsl_body_comment()
		} else {
			tree = parser.Acsl_comment()
		}
		if parseErrors.err != nil {
			return nil, fmt.Errorf("parse ACSL block %d in %s: %w", i+1, block.Start.File, parseErrors.err)
		}
		if block.InInterface && !block.InFunction {
			comment := tree.(*acsl.Acsl_commentContext).Acsl_comment_contract()
			if comment == nil || !isInterfaceContract(comment.Function_contract()) {
				return nil, fmt.Errorf("%s:%d: only requires and ensures are supported on interface methods", block.Start.File, block.Start.Line)
			}
		}

		builder := newACSLBuilder(spec, block)
		if err := builder.BuildFromAcslComment(tree); err != nil {
			return nil, fmt.Errorf("build ACSL block %d in %s: %w", i+1, block.Start.File, err)
		}

		// JSON files are needed only for diagnostics and should not affect
		// on the success of building the SpecModule.
		// jsonStr, err := DumpTreeAsJSON(parser, tokens, tree.(antlr.Tree))
		// if err != nil {
		// 	log.Warnf("could not serialize ACSL tree for block %d: %v", i+1, err)
		// } else if path, err := writeJSONForBlock("acsl_trees", block, jsonStr, i); err != nil {
		// 	log.Warnf("could not write ACSL tree for block %d: %v", i+1, err)
		// } else {
		// 	log.Debug("ACSL AST written: ", path)
		// }

		// if data, err := json.MarshalIndent(spec, "", "  "); err != nil {
		// 	log.Warnf("could not serialize spec after block %d: %v", i+1, err)
		// } else if path, err := writeSpecModuleJSON("acsl_trees", string(data), "spec_"+strconv.Itoa(i)); err != nil {
		// 	log.Warnf("could not write spec after block %d: %v", i+1, err)
		// } else {
		// 	log.Debug("Spec written: ", path)
		// }
	}

	// if data, err := json.MarshalIndent(spec, "", "  "); err != nil {
	// 	log.Warnf("could not serialize final spec: %v", err)
	// } else if path, err := writeSpecModuleJSON("acsl_trees", string(data), "spec_final"); err != nil {
	// 	log.Warnf("could not write final spec: %v", err)
	// } else {
	// 	log.Debug("Final spec written: ", path)
	// }

	//return spec, fmt.Errorf("BuildSpecModuleACSL_ANTLR not implemented")
	return spec, nil
}

func writeSpecModuleJSON(outDir string, jsonStr string, filename string) (string, error) {

	name := filename + ".json"
	path := filepath.Join(outDir, name)

	if err := os.MkdirAll(outDir, 0o755); err != nil {
		return "", err
	}
	if err := os.WriteFile(path, []byte(jsonStr), 0o644); err != nil {
		return "", err
	}
	return path, nil
}

//go:build gobra_uint64

package gobra

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gpma/framework/gobra_runner"
	"gpma/framework/gosl/bind"
	"gpma/framework/gosl/front"
	"gpma/framework/parser"
	uint64examples "gpma/framework/plugin/gobra/testdata/uint64"
)

// Positive means a reported bug; negative means no reported bug.
func TestUint64FalsePositive(t *testing.T) {
	if uint64examples.FalsePositive() != 0 {
		t.Fatal("the contract should hold under Go's wrapping uint64 arithmetic")
	}
	result := verifyUint64Example(t, "false_positive")
	if result.Success {
		t.Fatal("expected a false alarm for the wrap-to-zero postcondition")
	}
	for _, diagnostic := range result.Errors {
		if strings.Contains(strings.ToLower(diagnostic.Message), "postcondition") ||
			strings.Contains(strings.ToLower(diagnostic.Kind), "postcondition") {
			return
		}
	}
	t.Fatalf("expected a postcondition failure, not an unrelated error:\n%s", result.RawOutput)
}

func TestUint64FalseNegative(t *testing.T) {
	if uint64examples.FalseNegative() > 0 {
		t.Fatal("the contract should fail under Go's wrapping uint64 arithmetic")
	}
	result := verifyUint64Example(t, "false_negative")
	if !result.Success {
		t.Fatalf("expected the unbounded model to miss the overflow bug:\n%s", result.RawOutput)
	}
}

func verifyUint64Example(t *testing.T, name string) *gobra_runner.VerificationResult {
	t.Helper()
	path := filepath.Join("testdata", "uint64", name+".go")
	astData, err := parser.NewParser().ParseFile(path)
	if err != nil {
		t.Fatal(err)
	}
	blocks := front.CollectRawBlocks(astData.FileSet, astData.File, path)
	spec, err := front.BuildSpecModule(blocks)
	// The legacy builder returns a populated module with this placeholder
	// error even on success; Framework.ProcessFile also uses that module.
	if err != nil && err.Error() != "BuildSpecModuleACSL_ANTLR not implemented" {
		t.Fatal(err)
	}
	if spec == nil || len(spec.FuncContracts) != 1 || len(spec.FuncContracts[0].Ensures) != 1 {
		t.Fatal("expected one parsed contract with one postcondition")
	}
	astData, err = bind.Bind(astData, spec)
	if err != nil {
		t.Fatal(err)
	}
	generated, err := GenerateGobra(astData, path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(generated.GobraCode, "\nensures x ") {
		t.Fatal("GPMA postcondition was not translated to Gobra")
	}
	want, err := os.ReadFile(filepath.Join("testdata", "uint64", name+".gobra"))
	if err != nil {
		t.Fatal(err)
	}
	if generated.GobraCode != string(want) {
		t.Fatalf("generated Gobra differs from the checked-in example:\n%s", generated.GobraCode)
	}

	settings := gobra_runner.DefaultSettings()
	settings.CheckOverflow = false
	// This opt-in suite uses an existing native verifier, never a backend image.
	settings.ExecutionBackend = gobra_runner.BackendNative
	ctx, cancel := context.WithTimeout(context.Background(), settings.Timeout)
	defer cancel()
	result, err := gobra_runner.New(settings).Verify(ctx, gobra_runner.VerificationRequest{
		GeneratedCode: generated.GobraCode,
		Mapping:       generated.HybridMapping,
	})
	if err != nil {
		t.Fatal(err)
	}
	if result.TimedOut {
		t.Fatalf("verifier timed out:\n%s", result.RawOutput)
	}
	return result
}

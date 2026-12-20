package dynamicchecks_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestDynamicChecksAssertBeforeClosingBrace(t *testing.T) {
	t.Run("empty function", func(t *testing.T) {
		output, err := runInstrumentedProgram(t, `package main
func main() {
	/*@ assert \false; */
}
`)
		if err == nil || !strings.Contains(output, "panic: check failed at ") || !strings.Contains(output, "input.go:3: assertion") {
			t.Fatalf("expected assertion failure at input.go:3, got %v\n%s", err, output)
		}
	})

	t.Run("nested block", func(t *testing.T) {
		const source = `package main
func main() {
	{
		x := 7
		_ = x
		/*@ assert x == 7; */
	}
	return
}
`
		if output, err := runInstrumentedProgram(t, source); err != nil {
			t.Fatalf("expected block-local assertion to pass, got %v\n%s", err, output)
		}
		// Check that the assertion was actually emitted.
		output, err := runInstrumentedProgram(t, strings.Replace(source, "x := 7", "x := 8", 1))
		if err == nil || !strings.Contains(output, "input.go:6: assertion") {
			t.Fatalf("expected assertion failure at input.go:6, got %v\n%s", err, output)
		}
	})

	t.Run("before and inside block", func(t *testing.T) {
		output, err := runInstrumentedProgram(t, `package main
func main() {
	x := 1
	/*@ assert x == 1; */
	{
		x = 2
		/*@ assert x == 2; */
		/*@ assert x == 3; */
	}
}
`)
		if err == nil || !strings.Contains(output, "input.go:8: assertion") {
			t.Fatalf("expected only the last assertion to fail, got %v\n%s", err, output)
		}
	})

	t.Run("clause boundaries", func(t *testing.T) {
		output, err := runInstrumentedProgram(t, `package main
func main() {
	switch 1 {
	case 0:
		/*@ assert \false; */
	case 1:
		x := 7
		_ = x
		/*@ assert x == 7; */
	}
	select {
	default:
		/*@ assert \false; */
	}
}
`)
		if err == nil || !strings.Contains(output, "input.go:13: assertion") {
			t.Fatalf("expected only the selected default to fail, got %v\n%s", err, output)
		}
	})
}

func TestDynamicChecksSwitchCaseAssertion(t *testing.T) {
	// Reproduce issue #75 and run the switch with both a matching and a nonmatching value.
	output, err := runInstrumentedProgram(t, `package main

import "fmt"

func check(n int) {
	/*@ assert \true; */
	_ = 0
	switch n {
	case 1:
		/*@ assert \false; */
		return
	}
}

func main() {
	check(0)
	fmt.Println("unselected clause returned")
	check(1)
}
`)
	if !strings.Contains(output, "unselected clause returned") {
		t.Fatalf("switch failed when the case was skipped: %v\n%s", err, output)
	}
	if err == nil || !strings.Contains(output, "check failed") {
		t.Fatalf("expected an assertion failure in the selected case, got %v\n%s", err, output)
	}
}

func TestDynamicChecksSwitchDefaultAssertion(t *testing.T) {
	output, err := runInstrumentedProgram(t, `package main

import "fmt"

func check(n int) {
	switch n {
	case 1:
		return
	default:
		/*@ assert \false; */
		return
	}
}

func main() {
	check(1)
	fmt.Println("unselected clause returned")
	check(0)
}
`)
	if !strings.Contains(output, "unselected clause returned") {
		t.Fatalf("switch failed when the default was skipped: %v\n%s", err, output)
	}
	if err == nil || !strings.Contains(output, "check failed") {
		t.Fatalf("expected an assertion failure in the default clause, got %v\n%s", err, output)
	}
}

func TestDynamicChecksTypeSwitchCaseAssertion(t *testing.T) {
	output, err := runInstrumentedProgram(t, `package main

import "fmt"

func check(value any) {
	switch value.(type) {
	case int:
		/*@ assert \false; */
		return
	}
}

func main() {
	check("text")
	fmt.Println("unselected clause returned")
	check(1)
}
`)
	if !strings.Contains(output, "unselected clause returned") {
		t.Fatalf("type switch failed when the case was skipped: %v\n%s", err, output)
	}
	if err == nil || !strings.Contains(output, "check failed") {
		t.Fatalf("expected an assertion failure in the selected type case, got %v\n%s", err, output)
	}
}

func TestDynamicChecksSelectCaseAssertion(t *testing.T) {
	output, err := runInstrumentedProgram(t, `package main

import "fmt"

func check(ch chan int) {
	select {
	case ch <- 1:
		/*@ assert \false; */
		return
	default:
		return
	}
}

func main() {
	check(nil)
	fmt.Println("unselected clause returned")
	check(make(chan int, 1))
}
`)
	if !strings.Contains(output, "unselected clause returned") {
		t.Fatalf("select failed when the send case was skipped: %v\n%s", err, output)
	}
	if err == nil || !strings.Contains(output, "check failed") {
		t.Fatalf("expected an assertion failure in the selected send case, got %v\n%s", err, output)
	}
}

func runInstrumentedProgram(t *testing.T, source string) (string, error) {
	t.Helper()
	dir := t.TempDir()
	input := filepath.ToSlash(filepath.Join(dir, "input.go"))
	if err := os.WriteFile(input, []byte(source), 0o644); err != nil {
		t.Fatal(err)
	}

	generated, err := runDynamicChecksPlugin(input)
	if err != nil {
		t.Fatal(err)
	}
	program := filepath.Join(dir, "instrumented.go")
	if err := os.WriteFile(program, []byte(generated), 0o644); err != nil {
		t.Fatal(err)
	}

	cmd := exec.CommandContext(t.Context(), "go", "run", program)
	cmd.Env = append(cmd.Environ(), "CHECK_MODE=panic")
	output, err := cmd.CombinedOutput()
	return string(output), err
}

func TestTrailingAssertLetUsesLocalTypes(t *testing.T) {
	output, err := runInstrumentedProgram(t, `package main
func main() {
	x := 1
	/*@ assert (\let n = x; n + 1) > x; */
	{
		x := int64(2)
		_ = x
		/*@ assert (\let n = x; n + 1) > x; */
	}
	switch x {
	case 1:
		x := int32(3)
		_ = x
		/*@ assert (\let n = x; n + 1) > x; */
	}
	select {
	default:
		x := uint64(4)
		_ = x
		/*@ assert (\let n = x; n + 1) > x; */
	}
}
`)
	if err != nil {
		t.Fatalf("trailing assertions with local types failed: %v\n%s", err, output)
	}
}

package main

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Run the actual CLI in a subprocess so os.Exit and plugin registration
// are exercised together, without building another framework executable.
func TestWhyMLExitStatus(t *testing.T) {
	if os.Getenv("GPMA_TEST_CLI") == "1" {
		os.Args = append([]string{"gpma"}, os.Args[3:]...)
		main()
		return
	}
	for _, tc := range []struct {
		name, src, config string
		success           bool
	}{
		{"success", "func f(x int)int{return x}", "", true},
		{"critical", "func f(){c:=make(chan int);<-c}", "", false},
		{"fatal", "func f(){missing()}", "", false},
		{"solver", "func f(x int)int{return x}", "prove:true;why3:/missing/why3", false},
	} {
		for _, mode := range []string{"file", "project"} {
			t.Run(mode+"/"+tc.name, func(t *testing.T) {
				dir := t.TempDir()
				path := filepath.Join(dir, "input.go")
				if err := os.WriteFile(path, []byte("package p\n"+tc.src), 0644); err != nil {
					t.Fatal(err)
				}
				args := []string{"-test.run=^TestWhyMLExitStatus$", "--", mode, "-p", "whyml"}
				if tc.config != "" {
					args = append(args, "--plugin-config", "whyml:"+tc.config)
				}
				if mode == "file" {
					args = append(args, path)
				} else {
					args = append(args, dir, t.TempDir())
				}
				ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
				defer cancel()
				cmd := exec.CommandContext(ctx, os.Args[0], args...)
				cmd.Env = append(os.Environ(), "GPMA_TEST_CLI=1")
				cmd.Dir = t.TempDir()
				out, err := cmd.CombinedOutput()
				if (err == nil) != tc.success || ctx.Err() != nil || (!tc.success && !strings.Contains(string(out), "processing failed")) {
					t.Fatalf("%v: %s", err, out)
				}
			})
		}
	}
}

// Exercise package registration, default proof, non-zero status and the core
// search without relying on an installed SMT solver.
func TestWhyMLPackage(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "pkg")
	core := filepath.Join(dir, "whyml", "goroutines", "core")
	for _, d := range []string{input, core} {
		if err := os.MkdirAll(d, 0755); err != nil {
			t.Fatal(err)
		}
	}
	write := func(path, text string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(text), 0755); err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range []string{"channel.mlw", "progress.mlw"} {
		write(filepath.Join(core, name), "module Test end")
	}
	write(filepath.Join(input, "workers.go"), "package p\nfunc send(c chan<- int){c<-42}")
	entry := filepath.Join(input, "main.go")
	write(entry, "package p\nfunc Receive()int{c:=make(chan int);go send(c);return <-c}")
	why3 := filepath.Join(dir, "why3")
	write(why3, `#!/bin/sh
while [ "$#" -gt 1 ]; do
 if [ "$1" = -L ] && [ -f "$2/progress.mlw" ]; then
  echo '{"term":{"goal_name":"receive"},"prover-result":{"answer":"Valid","time":0.1,"status":"exited with status 0"}}'
  exit 0
 fi
 shift
done
exit 1
`)
	run := func(wantOK bool, want string) {
		t.Helper()
		ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
		defer cancel()
		cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestWhyMLExitStatus$", "--", "package", "-p", "whyml", "-c", "whyml:why3:"+why3, input)
		cmd.Dir = dir
		cmd.Env = append(os.Environ(), "GPMA_TEST_CLI=1", "GPMA_WHYML_CORE=")
		out, err := cmd.CombinedOutput()
		if (err == nil) != wantOK || !strings.Contains(string(out), want) {
			t.Fatalf("%v: %s", err, out)
		}
	}
	run(true, "1 proved, 0 skipped, 0 failed")
	write(why3, "#!/bin/sh\nexit 1\n")
	run(false, "0 proved, 0 skipped, 1 failed")
	write(entry, "package p\nfunc Receive()int{c:=make(chan int);return <-c}")
	run(false, "deadlock: P0 Receive receive c[C0] at main.go:2:")
}

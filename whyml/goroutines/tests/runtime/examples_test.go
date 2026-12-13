package runtime_test

import (
	"bufio"
	"context"
	"fmt"
	"math"
	"os"
	"os/exec"
	"slices"
	"strconv"
	"testing"
	"testing/synctest"
	"time"

	"gpma/whyml-demo/goroutines/examples"
)

func TestStreams(t *testing.T) {
	for round := 0; round < 8; round++ {
		t.Run(strconv.Itoa(round), func(t *testing.T) {
			t.Parallel()
			synctest.Test(t, func(t *testing.T) {
				xs := []int{math.MinInt, -1, 0, round, round, math.MaxInt}
				for _, x := range xs {
					if got := examples.Simple(x); got != x {
						t.Fatalf("Simple(%d) = %d", x, got)
					}
				}
				if a, b := examples.EchoPair(round, -1); a != round || b != -1 {
					t.Fatalf("echo pair %d %d", a, b)
				}
				if a, b := examples.ConsumePair(); a != 0 || b != 1 {
					t.Fatalf("consume pair %d %d", a, b)
				}
				if got := examples.Echo(xs); !slices.Equal(got, xs) || len(examples.Echo(nil)) != 0 {
					t.Fatalf("echo %v", got)
				}
				for _, n := range []int{0, 1, 257} {
					values := examples.Consume(n)
					if len(values) != n {
						t.Fatalf("received %d of %d", len(values), n)
					}
					for i, v := range values {
						if i != v {
							t.Fatalf("message %d = %d", i, v)
						}
					}
				}
			})
		})
	}
}

func TestAddition(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		for _, tc := range [][3]int{
			{37, 5, 42}, {0, 0, 0}, {-7, 3, -4}, {math.MinInt, math.MaxInt, -1},
			{math.MaxInt - 1, 1, math.MaxInt}, {math.MinInt + 1, -1, math.MinInt},
			// Machine overflow, outside the mathematical correspondence.
			{math.MaxInt, 1, math.MinInt}, {math.MinInt, -1, math.MaxInt},
		} {
			a, b, want := tc[0], tc[1], tc[2]
			x, y, z := make(chan int), make(chan int), make(chan int)
			go examples.DirectXY(x, y, z)
			x <- a
			y <- b
			xy := <-z
			go examples.DirectYX(x, y, z)
			y <- b
			x <- a
			yx := <-z
			if xy != want || yx != want || examples.Summer(a, b) != want || examples.Adder(a, b) != want {
				t.Fatalf("sum of %d and %d, want %d", a, b, want)
			}
		}
	})
}

func referencePrime(n int) bool {
	for d := 2; d <= n/d; d++ {
		if n%d == 0 {
			return false
		}
	}
	return n >= 2
}

// Exercise the infinite sieve in a bounded child process.
func TestSieve(t *testing.T) {
	if os.Getenv("WHYML_SIEVE_CHILD") == "1" {
		examples.RunSieve()
		return
	}
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestSieve$")
	cmd.Env = append(os.Environ(), "WHYML_SIEVE_CHILD=1", "GORACE=halt_on_error=1")
	cmd.Stderr = os.Stderr
	out, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() {
		cancel()
		if err := cmd.Wait(); err == nil || cmd.ProcessState == nil || cmd.ProcessState.ExitCode() != -1 {
			t.Errorf("unexpected sieve exit: %v", err)
		}
	}()
	reader := bufio.NewReader(out)
	for i, want := 0, 2; i < 128; want++ {
		if !referencePrime(want) {
			continue
		}
		var got int
		if _, err := fmt.Fscan(reader, &got); err != nil || got != want {
			t.Fatalf("prime %d = %d, want %d, err %v", i, got, want, err)
		}
		i++
	}
}

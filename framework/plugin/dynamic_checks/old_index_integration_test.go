package dynamicchecks_test

import (
	"strings"
	"testing"
)

func TestOldIndexUsesEntryIndexAndCurrentElement(t *testing.T) {
	output, err := runInstrumentedProgram(t, `package main

/*@ ensures a[\old(i)] == 7 && \old(a[i]) == 3; */
func update(a []int, i int) {
	a[i] = 7
	i++
}

func main() { update([]int{3, 5}, 0) }
`)
	if err != nil {
		t.Fatalf("expected updated element at original index: %v\n%s", err, output)
	}
}

func TestOldIndexReportsViolation(t *testing.T) {
	output, err := runInstrumentedProgram(t, `package main

/*@ ensures a[\old(i)] == 7; */
func advance(a []int, i int) { i++ }

func main() { advance([]int{3, 7}, 0) }
`)
	if err == nil || !strings.Contains(output, "postcondition") {
		t.Fatalf("expected failed postcondition at original index: %v\n%s", err, output)
	}
}

func TestOldIndexAvoidsNameCollisions(t *testing.T) {
	output, err := runInstrumentedProgram(t, `package main

/*@ ensures a[\old(i)] == __old_i && a[\old(i)+1] == 8; */
func advance(a []int, i, __old_i int) {
	__old_1 := 1
	i += __old_1
}

func main() { advance([]int{7, 8}, 0, 7) }
`)
	if err != nil {
		t.Fatalf("snapshot name conflicts with source: %v\n%s", err, output)
	}
}

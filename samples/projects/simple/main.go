package main

import (
	"fmt"
)

// check prints a message when the precondition holds.
/*@
requires (f == \true);
assigns \nothing;
*/
func check(f bool) {
	fmt.Printf("Passed\n")
}

func main() {
	check(false)
}

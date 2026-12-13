package main

/*@ ensures a[\old(i)] == 7; */
func preserve(a []int, i int) {}

func main() { preserve([]int{7}, 0) }

package examples

func source(x int, out chan<- int) {
	out <- x
}

/*@ ensures \result == x; */
func Simple(x int) int {
	c := make(chan int)
	go source(x, c)
	return <-c
}

func echo(in <-chan int, out chan<- int, n int) {
	for i := 0; i < n; i++ {
		x := <-in
		out <- x
	}
}

// Echo collects an arbitrary finite prefix for observation.
func Echo(xs []int) []int {
	in, out := make(chan int), make(chan int)
	go echo(in, out, len(xs))
	result := make([]int, len(xs))
	for i, x := range xs {
		in <- x
		result[i] = <-out
	}
	return result
}

func produce(n int, out chan<- int) {
	for i := 0; i < n; i++ {
		out <- i
	}
}

// Consume requires n >= 0.
func Consume(n int) []int {
	c := make(chan int)
	go produce(n, c)
	result := make([]int, n)
	for i := range result {
		result[i] = <-c
	}
	return result
}

func DirectXY(x, y <-chan int, result chan<- int) {
	a := <-x
	b := <-y
	result <- a + b
}

func DirectYX(x, y <-chan int, result chan<- int) {
	b := <-y
	a := <-x
	result <- a + b
}

func summer(x, y <-chan int, result chan<- int) {
	u, v, w := make(chan int), make(chan int), make(chan int)
	go echo(u, v, 1)
	go echo(v, w, 1)
	a := <-x
	u <- a
	c := <-w
	b := <-y
	result <- c + b
}

func adder(x, y <-chan int, result chan<- int) {
	u, v := make(chan int), make(chan int)
	go echo(x, u, 1)
	go echo(v, result, 1)
	b := <-y
	a := <-u
	v <- a + b
}

/*@ ensures \result == a + b; */
func Summer(a, b int) int {
	x, y, z := make(chan int), make(chan int), make(chan int)
	go summer(x, y, z)
	x <- a
	y <- b
	return <-z
}

/*@ ensures \result == a + b; */
func Adder(a, b int) int {
	x, y, z := make(chan int), make(chan int), make(chan int)
	go adder(x, y, z)
	x <- a
	y <- b
	return <-z
}

// Finite clients expose both positions to the automatic protocol translator.
/*@ ensures \result_0 == a && \result_1 == b; */
func EchoPair(a, b int) (int, int) {
	in, out := make(chan int), make(chan int)
	go echo(in, out, 2)
	in <- a
	first := <-out
	in <- b
	return first, <-out
}

/*@ ensures \result_0 == 0 && \result_1 == 1; */
func ConsumePair() (int, int) {
	c := make(chan int)
	go produce(2, c)
	return <-c, <-c
}

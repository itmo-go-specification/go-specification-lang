package examples

import "fmt"

// startup: send on out. Each successful send renews the obligation.
func generate(out chan<- int) {
	for n := 2; ; n++ {
		out <- n
	}
}

func filter(src <-chan int, filt chan<- int, p int) {
	for {
		n := <-src
		if n%p != 0 {
			filt <- n
		}
	}
}

// The first rendezvous on out precedes delegation of its writer.
func sieve(src <-chan int, out chan<- int) {
	p := <-src
	out <- p
	filt := make(chan int)
	go sieve(filt, out)
	go filter(src, filt, p)
}

// RunSieve prints successive primes until the process exits.
func RunSieve() {
	in, out := make(chan int), make(chan int)
	go sieve(in, out)
	go generate(in)
	for {
		fmt.Println(<-out)
	}
}

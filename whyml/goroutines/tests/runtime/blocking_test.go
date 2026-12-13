package runtime_test

import (
	"testing"
	"testing/synctest"

	"gpma/whyml-demo/goroutines/examples"
)

// Wait observes durable blocking. Supply the missing partner only afterwards.
func TestMissingPartner(t *testing.T) {
	for _, send := range []bool{false, true} {
		synctest.Test(t, func(t *testing.T) {
			c := make(chan int)
			done := false
			go func() {
				if send {
					c <- 1
				} else {
					<-c
				}
				done = true
			}()
			synctest.Wait()
			if done {
				t.Fatal("unpaired operation completed")
			}
			if send {
				<-c
			} else {
				c <- 1
			}
			synctest.Wait()
			if !done {
				t.Fatal("paired operation did not complete")
			}
		})
	}
}

func TestCrossedOrder(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		x, y, z := make(chan int), make(chan int), make(chan int)
		go examples.DirectYX(x, y, z)
		sent := false
		go func() {
			x <- 37
			sent = true
			y <- 5
		}()
		synctest.Wait()
		if sent {
			t.Fatal("x completed before y")
		}
		// Rescue the deadlocked pair, then drain the displaced message.
		y <- 11
		if <-z != 48 || <-y != 5 {
			t.Fatal("unexpected recovery")
		}
	})
}

package main

/*@ ensures \true; */
func value(__result_0 int) int { return __result_0 }

func main() {
	if value(7) != 7 {
		panic("value(7) must return 7")
	}
}

package main

const demo = "../../whyml-demo/goroutines"
const models = demo + "/models"

type model struct {
	path, solver string
	split        bool
	goals        map[string]int
}

// Expected multiplicities after the selected Why3 transformation.
var suite = []model{
	{"core/channel.mlw", "alt-ergo", false, map[string]int{"make'vc": 1, "send'vc": 1, "recv'vc": 1, "membership": 1, "forward_prefix": 1, "ordered_append": 1, "echo_step'vc": 1, "forward_satisfaction'vc": 1}},
	{"core/progress.mlw", "z3", false, map[string]int{"sync'vc": 1, "transfer'vc": 1, "delegate'vc": 1}},
	{"core/primes.mlw", "alt-ergo", true, map[string]int{"sufficient": 1, "survive'vc": 1, "first_prime'vc": 2, "factorial'vc": 3, "factor'vc": 5, "larger'vc": 7}},
	{models + "/streams.mlw", "z3", false, map[string]int{"simple'vc": 1, "echo_accept'vc": 1, "echo_resume'vc": 1, "echo'vc": 1, "consume'vc": 1}},
	{models + "/add.mlw", "cvc5", false, map[string]int{"direct'vc": 1, "summer'vc": 1, "adder'vc": 1}},
	{models + "/pipeline.mlw", "alt-ergo", true, map[string]int{"empty'vc": 1, "append'vc": 2, "skip'vc": 1, "divisor_contract'vc": 9, "fresh_prime'vc": 4, "pass'vc": 2, "filter_contract'vc": 3, "reject'vc": 1, "node'vc": 1, "dropped'vc": 7, "pump'vc": 33}},
	{models + "/sieve.mlw", "alt-ergo", true, map[string]int{"boot'vc": 2, "publish'vc": 2, "forward'vc": 7, "next'vc": 13, "main'vc": 9}},
	{"tests/positive/reachable.mlw", "z3", false, map[string]int{"reachable'vc": 1}},
	{"tests/positive/first_rounds.mlw", "alt-ergo", true, map[string]int{"first_rounds'vc": 7}},
	{"tests/negative/witnesses.mlw", "alt-ergo", false, map[string]int{"crossed": 1, "missing_sender": 1, "missing_reader": 1, "corrupted_prefix": 1, "wrong_value": 1, "failed_promise": 1, "two_readers": 1, "two_writers": 1, "stalled_rank": 1, "busy_filter": 1}},
	{"tests/negative/cmp.mlw", "z3", false, map[string]int{"vacuous": 1, "unreachable": 1}},
}

var protocols = []struct {
	entry, goal string
	count       int
}{
	{"Simple", "simple'vc", 3},
	{"EchoPair", "echoPair'vc", 9},
	{"ConsumePair", "consumePair'vc", 5},
	{"Summer", "summer1'vc", 13},
	{"Adder", "adder1'vc", 11},
}

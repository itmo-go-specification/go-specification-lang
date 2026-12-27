package negative

type CheckedPicker interface {
	/*@ requires nonnegative: input >= 0;
	  ensures identity: \result == input; */
	Pick(input int) int
}

type WrongPicker int
type CorrectPicker int

func (v WrongPicker) Pick(arg int) int { return -1 }

func (v CorrectPicker) Pick(arg int) int { return arg }

func FailsRequiredArgument() int {
	var p CheckedPicker = CorrectPicker(0)
	return p.Pick(-1)
}

package success

/*@
  ensures same: \result <==> (left == right && len(left) > 0);
*/
func SameNonEmpty(left, right string) bool {
	return left != "" && left == right
}

/*@
  ensures longer: len(left) >= len(right) ==> \result == left;
  ensures shorter: len(left) < len(right) ==> \result == right;
  ensures size: len(\result) >= len(left) && len(\result) >= len(right);
*/
func Longer(left, right string) string {
	if len(left) < len(right) {
		return right
	}
	return left
}

/*@
  ensures value: \result == key + "=" + value;
  ensures size: len(\result) == len(key) + 1 + len(value);
*/
func KeyValue(key, value string) string {
	pair := key + "="
	pair += value
	return pair
}

/*@
  requires in_bounds: 0 <= index && index < len(text);
  ensures value: \result == text[index];
  ensures octet: 0 <= \result && \result <= 255;
*/
func ByteAt(text string, index int) byte {
	return text[index]
}

/*@
  requires bounds: 0 <= start && start <= end && end <= len(text);
  ensures value: \result == text[start:end];
  ensures size: len(\result) == end - start;
*/
func Substring(text string, start, end int) string {
	return text[start:end]
}

/*@
  requires bounds: 0 <= split && split <= len(text);
  ensures value: \result == text[split:] + text[:split];
  ensures size: len(\result) == len(text);
*/
func RotateLeft(text string, split int) string {
	return text[split:] + text[:split]
}

/*@
  ensures size: len(\result) == 2;
  ensures bytes: \result[0] == 195 && \result[1] == 169;
*/
func UTF8Example() string {
	return "\u00e9"
}

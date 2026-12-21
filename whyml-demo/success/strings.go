package success

// SameNonEmpty reports whether both strings are equal and non-empty.
/*@
  ensures same: \result <==> (left == right && len(left) > 0);
*/
func SameNonEmpty(left, right string) bool {
	return left != "" && left == right
}

// Longer returns the longer string, preferring left on ties.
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

// KeyValue joins the key and value with an equals sign.
/*@
  ensures value: \result == key + "=" + value;
  ensures size: len(\result) == len(key) + 1 + len(value);
*/
func KeyValue(key, value string) string {
	pair := key + "="
	pair += value
	return pair
}

// ByteAt returns the byte at index, not a Unicode code point.
/*@
  requires in_bounds: 0 <= index && index < len(text);
  ensures value: \result == text[index];
  ensures octet: 0 <= \result && \result <= 255;
*/
func ByteAt(text string, index int) byte {
	return text[index]
}

// Substring returns the bytes from start up to but not including end.
/*@
  requires bounds: 0 <= start && start <= end && end <= len(text);
  ensures value: \result == text[start:end];
  ensures size: len(\result) == end - start;
*/
func Substring(text string, start, end int) string {
	return text[start:end]
}

// RotateLeft moves the first split bytes to the end of text.
/*@
  requires bounds: 0 <= split && split <= len(text);
  ensures value: \result == text[split:] + text[:split];
  ensures size: len(\result) == len(text);
*/
func RotateLeft(text string, split int) string {
	return text[split:] + text[:split]
}

// UTF8Example returns a single code point encoded as two bytes.
/*@
  ensures size: len(\result) == 2;
  ensures bytes: \result[0] == 195 && \result[1] == 169;
*/
func UTF8Example() string {
	return "\u00e9"
}

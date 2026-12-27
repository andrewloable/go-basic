package runtime

// SameArray reports whether a and b are the same BASIC array, not only equal
// ones. REDIM and ERASE make another array of it.
func SameArray[T any](a, b []T) bool {
	return len(a) == len(b) && (len(a) == 0 || &a[0] == &b[0])
}

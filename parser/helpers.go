package parser

// MustAt is Get that returns nil when absent (convenient for chained reads).
func MustAt(v any, key string) any {
	n, _ := Get(v, key)
	return n
}

// Must64At is UintAt that returns 0 when absent.
func Must64At(v any, path string) uint64 {
	n, _ := UintAt(v, path)
	return n
}

// FloatAt returns the float at path.
func FloatAt(v any, path string) (float64, bool) {
	got, ok := Ptr(v, path)
	if !ok {
		return 0, false
	}
	return Float(got)
}

package parser

// Text node helpers: innertube text nodes are `{"runs": [...]}` or
// `{"simpleText": "..."}`.

// Runs returns the `runs` array of a text node.
func Runs(v any) ([]any, bool) {
	runs, ok := Get(v, "runs")
	if !ok {
		return nil, false
	}
	return Arr(runs)
}

// Text returns the concatenated text of all runs, or `simpleText`. It returns
// false when the node holds no text, matching `Option<String>`.
func Text(v any) (string, bool) {
	if simple, ok := Get(v, "simpleText"); ok {
		if s, ok := Str(simple); ok {
			return s, true
		}
	}
	runs, ok := Runs(v)
	if !ok {
		return "", false
	}
	out := ""
	for _, run := range runs {
		if s, ok := StrAt(run, "text"); ok {
			out += s
		}
	}
	return out, true
}

// RunItem is one run of a text node.
type RunItem struct {
	// Text is the run's text.
	Text string
	// Nav is the run's navigationEndpoint object (nil when absent).
	Nav any
	// HasNav reports whether Nav was present.
	HasNav bool
}

// RunItems returns the runs of a text node. Each run carries its text and
// optionally a navigationEndpoint (used to link artist/album names).
//
// Runs without a string `text` field are skipped, matching the Rust
// `filter_map`.
func RunItems(v any) []RunItem {
	runs, ok := Runs(v)
	if !ok {
		return nil
	}
	out := make([]RunItem, 0, len(runs))
	for _, r := range runs {
		t, ok := StrAt(r, "text")
		if !ok {
			continue
		}
		nav, has := Get(r, "navigationEndpoint")
		out = append(out, RunItem{Text: t, Nav: nav, HasNav: has})
	}
	return out
}

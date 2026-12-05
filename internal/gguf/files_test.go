package gguf

import "testing"

func TestValidateFiles(t *testing.T) {
	const one = "quant/model-00001-of-00002.gguf"
	const two = "quant/model-00002-of-00002.gguf"
	for _, tc := range []struct {
		name  string
		files []string
		valid bool
	}{
		{"whole", []string{"quant/model.gguf"}, true},
		{"numbered", []string{one, two}, true},
		{"three parts", []string{"x-00001-of-00003.gguf", "x-00002-of-00003.gguf", "x-00003-of-00003.gguf"}, true},
		{"no files", nil, false},
		{"first only", []string{one}, false},
		{"last only", []string{two}, false},
		{"reversed", []string{two, one}, false},
		{"repeated", []string{one, one}, false},
		{"mixed totals", []string{one, "quant/model-00002-of-00003.gguf"}, false},
		{"different model", []string{one, "quant/other-00002-of-00002.gguf"}, false},
		{"different directory", []string{one, "other/model-00002-of-00002.gguf"}, false},
		{"unrelated files", []string{"a.gguf", "b.gguf"}, false},
		{"wrong extension", []string{"a.txt"}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if err := ValidateFiles(tc.files); (err == nil) != tc.valid {
				t.Fatalf("ValidateFiles(%q) = %v, want valid=%v", tc.files, err, tc.valid)
			}
		})
	}
}

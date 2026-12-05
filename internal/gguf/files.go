// Package gguf validates the filenames that identify one GGUF model.
package gguf

import (
	"errors"
	"fmt"
	"path"
	"regexp"
	"strconv"
	"strings"
)

var partSuffix = regexp.MustCompile(`-[0-9]{5}-of-([0-9]{5})\.gguf$`)

// ValidateFiles accepts a whole file or every numbered sibling in load order.
// The caller validates repository paths and the identity of each file.
func ValidateFiles(names []string) error {
	if len(names) == 0 || !strings.HasSuffix(names[0], ".gguf") {
		return errors.New("expected a GGUF file or complete numbered GGUF split")
	}
	first := names[0]
	part := partSuffix.FindStringSubmatch(first)
	if part == nil {
		if len(names) == 1 {
			return nil
		}
		return errors.New("multiple GGUF files must be numbered parts of one model")
	}
	if path.Base(first) == part[0] {
		return errors.New("numbered GGUF parts require a model name")
	}
	prefix := strings.TrimSuffix(first, part[0])
	total, _ := strconv.Atoi(part[1]) // Exactly five decimal digits.
	if total != len(names) {
		return fmt.Errorf("GGUF split %q declares %d parts, selected %d", prefix, total, len(names))
	}
	for i, name := range names {
		want := fmt.Sprintf("%s-%05d-of-%05d.gguf", prefix, i+1, len(names))
		if name != want {
			return fmt.Errorf("incomplete or unordered GGUF split: expected %q, got %q", want, name)
		}
	}
	return nil
}

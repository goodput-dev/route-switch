package templates

import (
	"fmt"
	"regexp"
)

var placeholder = regexp.MustCompile(`\{[^{}]*\}`)

// Render replaces known placeholders in the original prompt. Braces in the
// replacement values are literal and unknown placeholders stay unchanged.
func Render(prompt string, variables map[string]interface{}) string {
	if len(variables) == 0 {
		return prompt
	}
	return placeholder.ReplaceAllStringFunc(prompt, func(match string) string {
		name := match[1 : len(match)-1]
		if value, ok := variables[name]; ok {
			return fmt.Sprint(value)
		}
		return match
	})
}

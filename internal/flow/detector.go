package flow

import "strings"

// DetectAdvance checks if the response contains the advance keyword.
// Returns the cleaned text (keyword removed) and whether advance was detected.
func DetectAdvance(response, keyword string) (string, bool) {
	if keyword == "" {
		keyword = "[ADVANCE]"
	}

	if strings.Contains(response, keyword) {
		cleaned := strings.ReplaceAll(response, keyword, "")
		cleaned = strings.TrimSpace(cleaned)
		return cleaned, true
	}

	return response, false
}

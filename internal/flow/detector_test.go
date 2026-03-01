package flow

import (
	"testing"
)

func TestDetectAdvance(t *testing.T) {
	tests := []struct {
		name     string
		response string
		keyword  string
		wantText string
		wantAdv  bool
	}{
		{
			name:     "advance detected",
			response: "I have enough information to proceed. [ADVANCE]",
			keyword:  "[ADVANCE]",
			wantText: "I have enough information to proceed.",
			wantAdv:  true,
		},
		{
			name:     "advance not present",
			response: "Can you tell me more about the project?",
			keyword:  "[ADVANCE]",
			wantText: "Can you tell me more about the project?",
			wantAdv:  false,
		},
		{
			name:     "advance in middle",
			response: "Here is the summary [ADVANCE] with extra text",
			keyword:  "[ADVANCE]",
			wantText: "Here is the summary  with extra text",
			wantAdv:  true,
		},
		{
			name:     "default keyword",
			response: "Done [ADVANCE]",
			keyword:  "",
			wantText: "Done",
			wantAdv:  true,
		},
		{
			name:     "custom keyword",
			response: "Ready [NEXT_STAGE]",
			keyword:  "[NEXT_STAGE]",
			wantText: "Ready",
			wantAdv:  true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			gotText, gotAdv := DetectAdvance(tt.response, tt.keyword)
			if gotAdv != tt.wantAdv {
				t.Errorf("DetectAdvance() advance = %v, want %v", gotAdv, tt.wantAdv)
			}
			if gotText != tt.wantText {
				t.Errorf("DetectAdvance() text = %q, want %q", gotText, tt.wantText)
			}
		})
	}
}

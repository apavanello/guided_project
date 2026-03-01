package llm

import "context"

// Message represents a chat message.
type Message struct {
	Role    string `json:"role"` // "system", "user", "assistant"
	Content string `json:"content"`
}

// Response represents a complete LLM response.
type Response struct {
	Content      string `json:"content"`
	FinishReason string `json:"finish_reason"`
	Usage        Usage  `json:"usage"`
}

// Usage represents token usage in a response.
type Usage struct {
	PromptTokens     int `json:"prompt_tokens"`
	CompletionTokens int `json:"completion_tokens"`
	TotalTokens      int `json:"total_tokens"`
}

// StreamChunk represents a single chunk in a streaming response.
type StreamChunk struct {
	Content string
	Done    bool
	Error   error
}

// Client is the interface for LLM providers.
type Client interface {
	// Chat sends messages and returns a complete response.
	Chat(ctx context.Context, messages []Message) (*Response, error)

	// ChatStream sends messages and returns a channel of streaming chunks.
	ChatStream(ctx context.Context, messages []Message) (<-chan StreamChunk, error)
}

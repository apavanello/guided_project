package llm

import (
	"fmt"
	"math"
	"net/http"
	"strconv"
	"time"

	gplog "github.com/apavanello/guided-project/internal/log"
)

// retryableStatusCodes are the HTTP status codes that should trigger a retry.
var retryableStatusCodes = map[int]bool{
	429: true, // Too Many Requests
	500: true, // Internal Server Error
	502: true, // Bad Gateway
	503: true, // Service Unavailable
}

// doWithRetry executes an HTTP request with exponential backoff retry.
func doWithRetry(client *http.Client, req *http.Request, maxRetries int) (*http.Response, error) {
	var lastErr error

	for attempt := 0; attempt <= maxRetries; attempt++ {
		if attempt > 0 {
			waitDuration := retryWait(attempt, req.Header.Get("Retry-After"))
			gplog.Warnf("LLM API retry %d/%d, waiting %v", attempt, maxRetries, waitDuration)
			time.Sleep(waitDuration)

			// Reset body for retry if possible
			if req.GetBody != nil {
				body, err := req.GetBody()
				if err != nil {
					return nil, fmt.Errorf("resetting request body: %w", err)
				}
				req.Body = body
			}
		}

		resp, err := client.Do(req)
		if err != nil {
			lastErr = fmt.Errorf("HTTP request failed: %w", err)
			continue
		}

		if !retryableStatusCodes[resp.StatusCode] {
			return resp, nil
		}

		// Store Retry-After for next attempt
		if ra := resp.Header.Get("Retry-After"); ra != "" {
			req.Header.Set("Retry-After", ra)
		}

		lastErr = fmt.Errorf("API returned status %d", resp.StatusCode)
		resp.Body.Close()
	}

	return nil, fmt.Errorf("max retries exceeded: %w", lastErr)
}

// retryWait calculates the wait duration for a retry attempt.
func retryWait(attempt int, retryAfter string) time.Duration {
	// Respect Retry-After header if present
	if retryAfter != "" {
		if seconds, err := strconv.Atoi(retryAfter); err == nil {
			return time.Duration(seconds) * time.Second
		}
	}

	// Exponential backoff: 1s, 3s, 9s
	baseWait := 1.0
	multiplier := math.Pow(3, float64(attempt-1))
	return time.Duration(baseWait*multiplier) * time.Second
}

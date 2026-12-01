package llm

import (
	"context"
	"errors"
	"testing"
)

func TestNormalizeModelErrorPreservesEndpointAndAPIClassification(t *testing.T) {
	upstream := &APIError{StatusCode: 429, Code: "rate_limit_exceeded", Message: "too many requests"}
	wrapped := errors.Join(errors.New("model request failed"), upstream)
	got := NormalizeModelError("https://models.example.test", "fast-model", wrapped)
	if got.Code != ModelErrorUpstreamRateLimited || got.Endpoint != "https://models.example.test" || got.Model != "fast-model" || got.UpstreamCode != "rate_limit_exceeded" || !errors.Is(got, upstream) || !got.Retryable() {
		t.Fatalf("unexpected model error: %+v", got)
	}
}

func TestNormalizeModelErrorClassifiesCancellationAndContextLimit(t *testing.T) {
	if got := NormalizeModelError("endpoint", "model", context.Canceled); got.Code != ModelErrorCancelled || got.Retryable() {
		t.Fatalf("unexpected cancellation: %+v", got)
	}
	if got := NormalizeModelError("endpoint", "model", &APIError{StatusCode: 400, Message: "maximum context length exceeded"}); got.Code != ModelErrorContextLimitExceeded || got.Retryable() {
		t.Fatalf("unexpected context limit: %+v", got)
	}
}

func TestNormalizeModelErrorClassifiesStreamServerErrorWithoutHTTPStatus(t *testing.T) {
	got := NormalizeModelError("endpoint", "model", &APIError{Code: "server_error", Message: "The model failed to generate a response."})
	if got.Code != ModelErrorUpstreamInternal || got.UpstreamCode != "server_error" || !got.Retryable() {
		t.Fatalf("stream server error classification = %+v", got)
	}
}

func TestBillingClassificationUsesStructuredStatusAndCodes(t *testing.T) {
	for _, tc := range []struct {
		name, code, message string
		status              int
		want                ModelErrorCode
	}{
		{"payment required", "", "unfamiliar diagnostic", 402, ModelErrorBillingOrQuotaExhausted},
		{"quota", "insufficient_quota", "unfamiliar diagnostic", 429, ModelErrorBillingOrQuotaExhausted},
		{"credits", "credit_balance_exhausted", "unfamiliar diagnostic", 429, ModelErrorBillingOrQuotaExhausted},
		{"organization spend", "organization_spend_limit_exceeded", "", 429, ModelErrorBillingOrQuotaExhausted},
		{"project spend", "project_spend_limit_exceeded", "", 429, ModelErrorBillingOrQuotaExhausted},
		{"organization usage", "organization_usage_limit_exceeded", "", 429, ModelErrorBillingOrQuotaExhausted},
		{"billing type in stream", "billing_error", "", 0, ModelErrorBillingOrQuotaExhausted},
		{"spend cap in stream", "enforced_spend_limit_reached", "", 0, ModelErrorBillingOrQuotaExhausted},
		{"free tier", "AllocationQuota.FreeTierOnly", "", 403, ModelErrorBillingOrQuotaExhausted},
		{"balance", "InsufficientBalance", "", 400, ModelErrorBillingOrQuotaExhausted},
		{"overdue", "PrepaidBillOverdue", "", 429, ModelErrorBillingOrQuotaExhausted},
		{"ordinary rate limit", "rate_limit_exceeded", "too many requests", 429, ModelErrorUpstreamRateLimited},
		{"allocation throttling", "Throttling.AllocationQuota", "Allocated quota exceeded", 429, ModelErrorUpstreamRateLimited},
		{"ordinary forbidden", "", "", 403, ModelErrorPermissionDenied},
		{"message alone", "", "insufficient balance; quota exhausted; 余额不足", 400, ModelErrorInvalidRequest},
		{"message alone with 429", "", "The free trial quota has been exhausted", 429, ModelErrorUpstreamRateLimited},
		{"code must match exactly", "unknown_insufficient_quota_suffix", "", 429, ModelErrorUpstreamRateLimited},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := NormalizeModelError("endpoint", "model", &APIError{StatusCode: tc.status, Code: tc.code, Message: tc.message})
			if got.Code != tc.want || got.HTTPStatus != tc.status {
				t.Fatalf("classification = %+v, want %s", got, tc.want)
			}
			if got.Code == ModelErrorBillingOrQuotaExhausted && (got.Retryable() || RetryableGenerateError(context.Background(), nil, got)) {
				t.Fatal("billing failure must not retry")
			}
		})
	}
}

func TestDecodeAPIBillingErrorFields(t *testing.T) {
	for _, payload := range []string{
		`{"error":{"code":"insufficient_quota","type":"invalid_request_error","message":"diagnostic"}}`,
		`{"error":{"type":"billing_error","message":"diagnostic"}}`,
		`{"error":{"type":"rate_limit_error","details":{"error_code":"enforced_spend_limit_reached"},"message":"diagnostic"}}`,
	} {
		got := NormalizeModelError("endpoint", "model", decodeAPIError(429, []byte(payload)))
		if got.Code != ModelErrorBillingOrQuotaExhausted || got.Retryable() {
			t.Fatalf("structured billing failure lost: %+v", got)
		}
	}
}

package observability

import (
	"context"
	"testing"
)

func TestObservabilityMiddleware(t *testing.T) {
	ctx := context.Background()
	_, _, err := NewObservabilityMiddleware(
		ctx,
		WithLogFormat("json"),
	)
	if err == nil {
		t.Errorf("should have errored with missing service name")
	}
}

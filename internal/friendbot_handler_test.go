package internal

import (
	"context"
	"net/http"
	"net/url"
	"testing"

	"go.opentelemetry.io/otel"
)

func TestLoadAddressMissingAddrReturnsMissingError(t *testing.T) {
	h := &FriendbotHandler{tracer: otel.Tracer(tracerName)}
	req := &http.Request{Form: url.Values{}}
	_, err := h.loadAddress(context.Background(), req)
	if err == nil || err.Error() != "missing destination account address" {
		t.Fatalf("expected missing destination account address error, got %v", err)
	}
}

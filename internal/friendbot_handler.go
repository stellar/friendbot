package internal

import (
	"context"
	"errors"
	"net/http"
	"net/url"

	"github.com/stellar/go-stellar-sdk/strkey"
	"github.com/stellar/go-stellar-sdk/support/render/hal"
	"github.com/stellar/go-stellar-sdk/support/render/problem"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
)

const (
	// Tracer name for friendbot service
	tracerName = "stellar-friendbot"
)

// FriendbotHandler causes an account at `Address` to be created.
type FriendbotHandler struct {
	Friendbot *Bot
	tracer    trace.Tracer
}

// NewFriendbotHandler returns friendbot handler based on the tracing enabled
func NewFriendbotHandler(fb *Bot) *FriendbotHandler {
	tracer := otel.Tracer(tracerName)
	return &FriendbotHandler{
		Friendbot: fb,
		tracer:    tracer,
	}

}

// Handle is a method that implements http.HandlerFunc
func (handler *FriendbotHandler) Handle(w http.ResponseWriter, r *http.Request) {
	ctx, span := handler.tracer.Start(r.Context(), "friendbot.init_http_request")
	defer span.End()

	// Add request attributes to span
	span.SetAttributes(
		attribute.String("http.method", r.Method),
		attribute.String("http.url", r.URL.String()),
		attribute.String("http.user_agent", r.UserAgent()),
	)

	result, err := handler.doHandle(ctx, r)
	if err != nil {
		problem.Render(r.Context(), w, err)
		span.SetStatus(codes.Error, err.Error())
		return
	}

	span.SetStatus(codes.Ok, codes.Ok.String())
	hal.Render(w, *result)
}

// doHandle is just a convenience method that returns the object to be rendered
func (handler *FriendbotHandler) doHandle(ctx context.Context, r *http.Request) (*TransactionResult, error) {
	ctx, span := handler.tracer.Start(ctx, "friendbot.parse_http_request")
	defer span.End()
	err := r.ParseForm()
	if err != nil {
		p := problem.BadRequest
		p.Detail = "Request parameters are not escaped or incorrectly formatted."
		span.SetStatus(codes.Error, err.Error())
		return nil, &p
	}

	address, err := handler.loadAddress(ctx, r)
	if err != nil {
		span.SetStatus(codes.Error, err.Error())
		return nil, problem.MakeInvalidFieldProblem("addr", err)
	}
	span.SetStatus(codes.Ok, codes.Ok.String())
	return handler.Friendbot.Pay(ctx, address)
}

func (handler *FriendbotHandler) loadAddress(ctx context.Context, r *http.Request) (string, error) {
	_, span := handler.tracer.Start(ctx, "minion.destination_address")
	defer span.End()

	address := r.Form.Get("addr")
	if address == "" {
		err := errors.New("missing destination account address")
		span.SetStatus(codes.Error, err.Error())
		span.SetAttributes(attribute.String("error.type", "missing_parameter"))
		return "", err
	}

	unescaped, err := url.QueryUnescape(address)
	if err != nil {
		span.SetStatus(codes.Error, err.Error())
		return unescaped, err
	}

	// Log the address for tracing (even if invalid)
	span.SetAttributes(attribute.String("destination.address", unescaped))

	// Check if it's a valid G address (account)
	if strkey.IsValidEd25519PublicKey(unescaped) {
		span.SetStatus(codes.Ok, codes.Ok.String())
		return unescaped, nil
	}

	// Check if it's a valid C address (contract)
	if strkey.IsValidContractAddress(unescaped) {
		if !handler.Friendbot.SupportsContractAddresses() {
			err = errors.New("contract addresses are not supported or enabled")
			span.SetStatus(codes.Error, err.Error())
			return unescaped, err
		}
		span.SetStatus(codes.Ok, codes.Ok.String())
		return unescaped, nil
	}

	err = errors.New("invalid address: must be a valid G or C address")
	span.SetStatus(codes.Error, err.Error())
	return unescaped, err
}

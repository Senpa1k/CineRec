package authctx

import (
	"context"
	"errors"
	"testing"
)

func TestWithUserIDAndUserIDFromContext(t *testing.T) {
	type requestKey struct{}
	parent := context.WithValue(context.Background(), requestKey{}, "request-value")

	ctx, err := WithUserID(parent, 42)
	if err != nil {
		t.Fatal(err)
	}
	if got, ok := UserIDFromContext(ctx); !ok || got != 42 {
		t.Fatalf("UserIDFromContext = %d, %t; want 42, true", got, ok)
	}
	if got := ctx.Value(requestKey{}); got != "request-value" {
		t.Fatalf("parent context value = %v, want request-value", got)
	}
}

func TestWithUserIDRejectsInvalidIDs(t *testing.T) {
	for _, tc := range []struct {
		name   string
		userID int
	}{
		{name: "zero", userID: 0},
		{name: "negative", userID: -1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx, err := WithUserID(context.Background(), tc.userID)
			if !errors.Is(err, ErrInvalidUserID) {
				t.Fatalf("WithUserID error = %v, want ErrInvalidUserID", err)
			}
			if got, ok := UserIDFromContext(ctx); ok {
				t.Fatalf("invalid ID was stored: %d", got)
			}
		})
	}
}

func TestUserIDFromContextRejectsMissingOrInvalidValue(t *testing.T) {
	if got, ok := UserIDFromContext(context.Background()); ok {
		t.Fatalf("missing ID returned %d, true", got)
	}

	ctx := context.WithValue(context.Background(), userIDKey{}, "42")
	if got, ok := UserIDFromContext(ctx); ok {
		t.Fatalf("wrong context value type returned %d, true", got)
	}
}

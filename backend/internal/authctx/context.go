package authctx

import (
	"context"
	"errors"
)

var ErrInvalidUserID = errors.New("invalid user ID")

type userIDKey struct{}

func WithUserID(ctx context.Context, userID int) (context.Context, error) {
	if userID < 1 {
		return ctx, ErrInvalidUserID
	}
	return context.WithValue(ctx, userIDKey{}, userID), nil
}

func UserIDFromContext(ctx context.Context) (int, bool) {
	userID, ok := ctx.Value(userIDKey{}).(int)
	if !ok || userID < 1 {
		return 0, false
	}
	return userID, true
}

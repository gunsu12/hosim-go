package audit

import (
	"context"
	"strings"
)

type actorContextKey struct{}

// ActorInfo menyimpan metadata identitas aktor dan korelasi permintaan dari transport layer.
type ActorInfo struct {
	ActorID       string
	ActorUsername string
	ActorRole     string
	CorrelationID string
}

// ContextWithActor menyisipkan ActorInfo ke dalam context.
func ContextWithActor(ctx context.Context, actor ActorInfo) context.Context {
	return context.WithValue(ctx, actorContextKey{}, actor)
}

// ActorFromContext mengambil ActorInfo dari context bila tersedia.
func ActorFromContext(ctx context.Context) (ActorInfo, bool) {
	if actor, ok := ctx.Value(actorContextKey{}).(ActorInfo); ok {
		return actor, true
	}
	return ActorInfo{}, false
}

// ResolveActor mengambil ActorInfo dari context, atau membentuk fallback yang valid dari operator string.
func ResolveActor(ctx context.Context, fallbackOperator string) ActorInfo {
	op := strings.TrimSpace(fallbackOperator)
	if op == "" {
		op = "SYSTEM"
	}

	if actor, ok := ActorFromContext(ctx); ok {
		if strings.TrimSpace(actor.ActorID) == "" {
			actor.ActorID = op
		}
		if strings.TrimSpace(actor.ActorUsername) == "" {
			actor.ActorUsername = op
		}
		if strings.TrimSpace(actor.ActorRole) == "" {
			actor.ActorRole = "SYSTEM"
		}
		return actor
	}

	return ActorInfo{
		ActorID:       op,
		ActorUsername: op,
		ActorRole:     "SYSTEM",
	}
}

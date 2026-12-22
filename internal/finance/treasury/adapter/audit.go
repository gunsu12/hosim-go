package adapter

import (
	"context"
	"time"

	"hosim-go/internal/audit"
	"hosim-go/internal/finance/treasury"
)

// AuditWriterAdapter mengadaptasi audit.AuditWriter menjadi treasury.AuditWriter.
type AuditWriterAdapter struct {
	writer audit.AuditWriter
}

var _ treasury.AuditWriter = (*AuditWriterAdapter)(nil)

// NewAuditWriterAdapter membuat adapter audit trail append-only untuk modul treasury.
func NewAuditWriterAdapter(writer audit.AuditWriter) *AuditWriterAdapter {
	return &AuditWriterAdapter{writer: writer}
}

// Write menulis audit entry menggunakan metadata actor terverifikasi dari context bila tersedia.
func (a *AuditWriterAdapter) Write(ctx context.Context, entry treasury.AuditEntry) error {
	if a.writer == nil {
		return nil
	}
	actor := audit.ResolveActor(ctx, entry.Actor)
	ts := entry.Timestamp
	if ts.IsZero() {
		ts = time.Now().UTC()
	}
	return a.writer.Write(ctx, audit.AuditEntry{
		ActorID:       actor.ActorID,
		ActorUsername: actor.ActorUsername,
		ActorRole:     actor.ActorRole,
		Action:        entry.Action,
		ResourceType:  entry.ResourceType,
		ResourceID:    entry.ResourceID,
		Before:        entry.Before,
		After:         entry.After,
		CorrelationID: actor.CorrelationID,
		Timestamp:     ts.UTC(),
	})
}

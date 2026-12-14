package database

import (
	"context"
	"testing"

	"gorm.io/gorm"
)

func TestWithTx_ReusesExistingContextTx(t *testing.T) {
	// Gunakan pointer sentinel gorm.DB non-nil untuk memverifikasi reuse tanpa membuka koneksi baru.
	existingTx := &gorm.DB{}
	ctx := ContextWithTx(context.Background(), existingTx)

	// Jika WithTx mencoba memanggil tm.db.WithContext(...) ketika tm.db nil, test akan panic.
	tm := NewTransactionManager(nil)

	called := false
	err := tm.WithTx(ctx, func(innerCtx context.Context) error {
		called = true
		if got := GetTxFromContext(innerCtx); got != existingTx {
			t.Fatalf("expected existing tx handle to be reused, got %v", got)
		}
		return nil
	})
	if err != nil {
		t.Fatalf("expected nil error, got %v", err)
	}
	if !called {
		t.Fatal("expected inner callback to be executed")
	}
}

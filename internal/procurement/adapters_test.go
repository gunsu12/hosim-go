package procurement

import (
	"context"
	"errors"
	"testing"
	"time"

	"hosim-go/internal/inventory"

	"github.com/shopspring/decimal"
)

type fakePurchaseStockPort struct {
	lastReceiveCmd *inventory.ReceivePurchaseCommand
	receiveResult  *inventory.ReceivePurchaseResult
	receiveErr     error

	lastReturnCmd *inventory.ReturnPurchaseCommand
	returnResult  *inventory.ReturnPurchaseResult
	returnErr     error
}

func (f *fakePurchaseStockPort) ReceivePurchase(_ context.Context, cmd inventory.ReceivePurchaseCommand) (*inventory.ReceivePurchaseResult, error) {
	f.lastReceiveCmd = &cmd
	return f.receiveResult, f.receiveErr
}

func (f *fakePurchaseStockPort) ReturnPurchase(_ context.Context, cmd inventory.ReturnPurchaseCommand) (*inventory.ReturnPurchaseResult, error) {
	f.lastReturnCmd = &cmd
	return f.returnResult, f.returnErr
}

type fakeAvailabilityReader struct {
	lastQuery *inventory.LowStockQuery
	rows      []inventory.StockAvailability
	total     int64
	err       error
}

func (f *fakeAvailabilityReader) GetAvailability(_ context.Context, _, _ string) (*inventory.StockAvailability, error) {
	return nil, nil
}

func (f *fakeAvailabilityReader) ListLowStock(_ context.Context, query inventory.LowStockQuery) ([]inventory.StockAvailability, int64, error) {
	f.lastQuery = &query
	return f.rows, f.total, f.err
}

func (f *fakeAvailabilityReader) GetStockIntelligence(_ context.Context, _ string, _ []string, _ int) (map[string]inventory.ItemStockIntelligence, error) {
	return map[string]inventory.ItemStockIntelligence{}, f.err
}

func (f *fakeAvailabilityReader) ListBalancesForReplenishment(_ context.Context, _ inventory.ReplenishmentQuery) ([]inventory.StockAvailability, error) {
	return f.rows, f.err
}

func TestInventoryAdapter_ReceivePurchase(t *testing.T) {
	expDate := time.Date(2028, time.June, 30, 0, 0, 0, 0, time.UTC)
	fakePort := &fakePurchaseStockPort{
		receiveResult: &inventory.ReceivePurchaseResult{
			StorageID:   "storage-1",
			ReferenceID: "grn-1",
			Lines: []inventory.ReceivePurchaseLineResult{
				{
					ItemID:          "item-1",
					StockBalanceID:  "bal-1",
					StockBatchID:    "batch-1",
					StockMovementID: "mov-1",
					QuantityAdded:   decimal.NewFromInt(100),
					BalanceBefore:   decimal.NewFromInt(50),
					BalanceAfter:    decimal.NewFromInt(150),
				},
			},
		},
	}

	adapter := NewInventoryAdapter(fakePort, nil)
	out, err := adapter.ReceivePurchase(context.Background(), StockReceiptInput{
		StorageID:       "storage-1",
		ReferenceID:     "grn-1",
		ReferenceNumber: "GRN/202612/0001",
		IdempotencyKey:  "grn-post-1",
		Actor:           "user-gudang",
		Items: []StockReceiptLineInput{
			{
				ItemID:        "item-1",
				BatchNumber:   "B-2026-01",
				ExpiredDate:   expDate,
				Quantity:      decimal.NewFromInt(100),
				HNA:           decimal.RequireFromString("1250.00"),
				PurchasePrice: decimal.RequireFromString("1100.50"),
				Notes:         "Penerimaan paracetamol",
			},
		},
	})
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}

	if fakePort.lastReceiveCmd == nil {
		t.Fatal("expected ReceivePurchase command to be forwarded")
	}
	if fakePort.lastReceiveCmd.IdempotencyKey != "grn-post-1" {
		t.Errorf("unexpected idempotency key: %s", fakePort.lastReceiveCmd.IdempotencyKey)
	}
	if len(fakePort.lastReceiveCmd.Items) != 1 {
		t.Fatalf("expected 1 forwarded item, got %d", len(fakePort.lastReceiveCmd.Items))
	}
	gotItem := fakePort.lastReceiveCmd.Items[0]
	if gotItem.BatchNumber != "B-2026-01" || !gotItem.ExpiredDate.Equal(expDate) {
		t.Errorf("unexpected batch/expiry forwarded: %+v", gotItem)
	}
	if !gotItem.Quantity.Equal(decimal.NewFromInt(100)) || !gotItem.HNA.Equal(decimal.RequireFromString("1250.00")) || !gotItem.PurchasePrice.Equal(decimal.RequireFromString("1100.50")) {
		t.Errorf("unexpected numeric values forwarded: %+v", gotItem)
	}

	if out.StorageID != "storage-1" || out.ReferenceID != "grn-1" || len(out.Lines) != 1 {
		t.Fatalf("unexpected output: %+v", out)
	}
	line := out.Lines[0]
	if line.StockBatchID != "batch-1" || line.StockMovementID != "mov-1" || !line.BalanceAfter.Equal(decimal.NewFromInt(150)) {
		t.Errorf("unexpected line output: %+v", line)
	}
}

func TestInventoryAdapter_ReturnPurchase(t *testing.T) {
	expDate := time.Date(2027, time.December, 31, 0, 0, 0, 0, time.UTC)
	fakePort := &fakePurchaseStockPort{
		returnResult: &inventory.ReturnPurchaseResult{
			StorageID:   "storage-1",
			ReferenceID: "ret-1",
			Lines: []inventory.ReturnPurchaseLineResult{
				{
					ItemID:            "item-1",
					StockBalanceID:    "bal-1",
					StockBatchID:      "batch-1",
					StockMovementID:   "mov-2",
					QuantityDeducted:  decimal.NewFromInt(20),
					UnitPurchasePrice: decimal.RequireFromString("1100.50"),
					BalanceBefore:     decimal.NewFromInt(150),
					BalanceAfter:      decimal.NewFromInt(130),
				},
			},
		},
	}

	adapter := NewInventoryAdapter(fakePort, nil)
	out, err := adapter.ReturnPurchase(context.Background(), StockReturnInput{
		StorageID:       "storage-1",
		ReferenceID:     "ret-1",
		ReferenceNumber: "RET/202612/0001",
		IdempotencyKey:  "ret-post-1",
		Reason:          "Kemasan rusak saat inspeksi",
		Actor:           "user-gudang",
		Items: []StockReturnLineInput{
			{
				ItemID:      "item-1",
				BatchNumber: "B-2026-01",
				ExpiredDate: expDate,
				Quantity:    decimal.NewFromInt(20),
				Notes:       "2 box rusak",
			},
		},
	})
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}

	if fakePort.lastReturnCmd == nil || fakePort.lastReturnCmd.Reason != "Kemasan rusak saat inspeksi" {
		t.Fatalf("unexpected return command forwarded: %+v", fakePort.lastReturnCmd)
	}
	if len(out.Lines) != 1 || !out.Lines[0].UnitPurchasePrice.Equal(decimal.RequireFromString("1100.50")) {
		t.Fatalf("expected UnitPurchasePrice snapshot 1100.50, got %+v", out.Lines)
	}
	if !out.Lines[0].QuantityDeducted.Equal(decimal.NewFromInt(20)) || !out.Lines[0].BalanceAfter.Equal(decimal.NewFromInt(130)) {
		t.Errorf("unexpected return output quantities: %+v", out.Lines[0])
	}
}

func TestInventoryAdapter_ListLowStock(t *testing.T) {
	storageID := "storage-central"
	fakeReader := &fakeAvailabilityReader{
		rows: []inventory.StockAvailability{
			{
				StockBalanceID:    "bal-1",
				StorageID:         storageID,
				ItemID:            "item-1",
				PhysicalQuantity:  decimal.NewFromInt(25),
				ReservedQuantity:  decimal.NewFromInt(10),
				AvailableQuantity: decimal.NewFromInt(15),
				MinStock:          decimal.NewFromInt(30),
				MaxStock:          decimal.NewFromInt(200),
			},
		},
		total: 1,
	}

	adapter := NewInventoryAdapter(nil, fakeReader)
	got, total, err := adapter.ListLowStock(context.Background(), LowStockFilter{
		StorageID: &storageID,
		ItemIDs:   []string{"item-1"},
		Page:      1,
		Limit:     20,
	})
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	if total != 1 || len(got) != 1 {
		t.Fatalf("expected 1 item, got len=%d total=%d", len(got), total)
	}
	if !got[0].AvailableQuantity.Equal(decimal.NewFromInt(15)) || !got[0].MinStock.Equal(decimal.NewFromInt(30)) {
		t.Errorf("unexpected snapshot: %+v", got[0])
	}
}

func TestInventoryAdapter_ErrorTranslation(t *testing.T) {
	tests := []struct {
		name       string
		invErr     error
		wantTarget error
	}{
		{
			name:       "insufficient stock",
			invErr:     inventory.ErrInsufficientStock,
			wantTarget: ErrInsufficientStockForReturn,
		},
		{
			name:       "insufficient batch stock",
			invErr:     inventory.ErrInsufficientBatchStock,
			wantTarget: ErrInsufficientStockForReturn,
		},
		{
			name:       "reservation exceeds stock",
			invErr:     inventory.ErrReservationExceedsStock,
			wantTarget: ErrInsufficientStockForReturn,
		},
		{
			name:       "batch not found",
			invErr:     inventory.ErrBatchNotFound,
			wantTarget: ErrBatchNotFoundForReturn,
		},
		{
			name:       "batch inactive",
			invErr:     inventory.ErrBatchInactive,
			wantTarget: ErrBatchNotFoundForReturn,
		},
		{
			name:       "batch and expiry required",
			invErr:     inventory.ErrBatchAndExpiryRequired,
			wantTarget: ErrBatchAndExpiryRequired,
		},
		{
			name:       "duplicate idempotency key",
			invErr:     inventory.ErrDuplicateIdempotencyKey,
			wantTarget: ErrDuplicateIdempotencyKey,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			adapter := NewInventoryAdapter(&fakePurchaseStockPort{
				receiveErr: tc.invErr,
				returnErr:  tc.invErr,
			}, nil)

			_, recvErr := adapter.ReceivePurchase(context.Background(), StockReceiptInput{})
			if !errors.Is(recvErr, tc.wantTarget) {
				t.Errorf("ReceivePurchase error = %v, want errors.Is(_, %v)", recvErr, tc.wantTarget)
			}

			_, retErr := adapter.ReturnPurchase(context.Background(), StockReturnInput{})
			if !errors.Is(retErr, tc.wantTarget) {
				t.Errorf("ReturnPurchase error = %v, want errors.Is(_, %v)", retErr, tc.wantTarget)
			}
		})
	}
}

func TestInventoryAdapter_NilDependencies(t *testing.T) {
	adapter := NewInventoryAdapter(nil, nil)

	if _, err := adapter.ReceivePurchase(context.Background(), StockReceiptInput{}); !errors.Is(err, errNilStockPort) {
		t.Errorf("expected errNilStockPort on ReceivePurchase, got %v", err)
	}
	if _, err := adapter.ReturnPurchase(context.Background(), StockReturnInput{}); !errors.Is(err, errNilStockPort) {
		t.Errorf("expected errNilStockPort on ReturnPurchase, got %v", err)
	}
	if _, _, err := adapter.ListLowStock(context.Background(), LowStockFilter{}); !errors.Is(err, errNilAvailPort) {
		t.Errorf("expected errNilAvailPort on ListLowStock, got %v", err)
	}
}

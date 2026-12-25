package inventory

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sort"
	"testing"
	"time"
	"uuid"

	"hosim-go/internal/middleware"
	"hosim-go/pkg/enums"

	"github.com/gin-gonic/gin"
	"github.com/shopspring/decimal"
)

type fakeDistStore struct {
	*fakeOpsStore
	distRequests map[string]*DistributionRequest
	dists        map[string]*StockDistribution
}

func newFakeDistStore() *fakeDistStore {
	return &fakeDistStore{
		fakeOpsStore: newFakeOpsStore(),
		distRequests: make(map[string]*DistributionRequest),
		dists:        make(map[string]*StockDistribution),
	}
}

func cloneDistRequest(r *DistributionRequest) *DistributionRequest {
	cp := *r
	cp.Items = make([]DistributionRequestItem, len(r.Items))
	copy(cp.Items, r.Items)
	cp.Distributions = make([]StockDistribution, len(r.Distributions))
	copy(cp.Distributions, r.Distributions)
	return &cp
}

func cloneDist(d *StockDistribution) *StockDistribution {
	cp := *d
	cp.Items = make([]StockDistributionItem, len(d.Items))
	copy(cp.Items, d.Items)
	return &cp
}

func (f *fakeDistStore) NextDistributionRequestNumber(_ context.Context, date time.Time) (string, error) {
	f.seq++
	return fmt.Sprintf("DRQ/%s/%05d", date.Format("200601"), f.seq), nil
}

func (f *fakeDistStore) CreateDistributionRequest(_ context.Context, req *DistributionRequest) error {
	f.distRequests[req.ID] = cloneDistRequest(req)
	return nil
}

func (f *fakeDistStore) UpdateDistributionRequestDraft(_ context.Context, req *DistributionRequest) error {
	cur, ok := f.distRequests[req.ID]
	if !ok {
		return ErrDistributionRequestNotFound
	}
	if cur.Status != DistributionRequestStatusOpen {
		return ErrDistributionRequestInvalidState
	}
	f.distRequests[req.ID] = cloneDistRequest(req)
	return nil
}

func (f *fakeDistStore) FindDistributionRequestByID(_ context.Context, id string) (*DistributionRequest, error) {
	r, ok := f.distRequests[id]
	if !ok {
		return nil, ErrDistributionRequestNotFound
	}
	cp := cloneDistRequest(r)
	cp.Distributions = nil
	for _, d := range f.dists {
		if d.DistributionRequestID != nil && *d.DistributionRequestID == id {
			cp.Distributions = append(cp.Distributions, *cloneDist(d))
		}
	}
	return cp, nil
}

func (f *fakeDistStore) FindDistributionRequestByIDForUpdate(ctx context.Context, id string) (*DistributionRequest, error) {
	return f.FindDistributionRequestByID(ctx, id)
}

func (f *fakeDistStore) ListDistributionRequests(_ context.Context, params ListDistributionRequestsParams) ([]DistributionRequest, int64, error) {
	var out []DistributionRequest
	for _, r := range f.distRequests {
		if params.Status != nil && r.Status != *params.Status {
			continue
		}
		if params.FromStorageID != "" && r.FromStorageID != params.FromStorageID {
			continue
		}
		if params.ToStorageID != "" && r.ToStorageID != params.ToStorageID {
			continue
		}
		out = append(out, *cloneDistRequest(r))
	}
	return out, int64(len(out)), nil
}

func (f *fakeDistStore) UpdateDistributionRequestStatus(_ context.Context, req *DistributionRequest) error {
	cur, ok := f.distRequests[req.ID]
	if !ok {
		return ErrDistributionRequestNotFound
	}
	cp := cloneDistRequest(req)
	cp.Items = cur.Items
	f.distRequests[req.ID] = cp
	return nil
}

func (f *fakeDistStore) UpdateDistributionRequestProgress(_ context.Context, req *DistributionRequest) error {
	f.distRequests[req.ID] = cloneDistRequest(req)
	return nil
}

func (f *fakeDistStore) NextDistributionNumber(_ context.Context, date time.Time) (string, error) {
	f.seq++
	return fmt.Sprintf("DST/%s/%05d", date.Format("200601"), f.seq), nil
}

func (f *fakeDistStore) ListAvailableBatchesForStorageItem(_ context.Context, storageID, itemID string) ([]AvailableBatchResponse, error) {
	bal, ok := f.balances[opsBalKey(storageID, itemID)]
	if !ok {
		return nil, nil
	}
	avail := bal.AvailableQuantity()
	if avail.IsNegative() {
		avail = decimal.Zero
	}
	var out []AvailableBatchResponse
	for _, bt := range f.batches {
		if bt.StockBalanceID != bal.ID || !bt.IsActive || !bt.Quantity.IsPositive() {
			continue
		}
		out = append(out, AvailableBatchResponse{
			BatchID:             bt.ID,
			StockBalanceID:      bal.ID,
			StorageID:           storageID,
			ItemID:              itemID,
			BatchNumber:         bt.BatchNumber,
			ExpiredDate:         bt.ExpiredDate.Format("2006-01-02"),
			Quantity:            bt.Quantity,
			AvailableBalanceQty: avail,
			HNA:                 bt.HNA,
			PurchasePrice:       bt.PurchasePrice,
			IsActive:            bt.IsActive,
		})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ExpiredDate < out[j].ExpiredDate })
	return out, nil
}

func (f *fakeDistStore) CreateDistribution(_ context.Context, dist *StockDistribution) error {
	f.dists[dist.ID] = cloneDist(dist)
	return nil
}

func (f *fakeDistStore) UpdateDistributionDraft(_ context.Context, dist *StockDistribution) error {
	cur, ok := f.dists[dist.ID]
	if !ok {
		return ErrDistributionNotFound
	}
	if cur.Status != DistributionStatusOpen {
		return ErrDistributionInvalidState
	}
	f.dists[dist.ID] = cloneDist(dist)
	return nil
}

func (f *fakeDistStore) FindDistributionByID(_ context.Context, id string) (*StockDistribution, error) {
	d, ok := f.dists[id]
	if !ok {
		return nil, ErrDistributionNotFound
	}
	return cloneDist(d), nil
}

func (f *fakeDistStore) FindDistributionByIDForUpdate(ctx context.Context, id string) (*StockDistribution, error) {
	return f.FindDistributionByID(ctx, id)
}

func (f *fakeDistStore) FindDistributionByDeliverIdempotencyKey(_ context.Context, key string) (*StockDistribution, error) {
	for _, d := range f.dists {
		if d.DeliverIdempotencyKey != nil && *d.DeliverIdempotencyKey == key {
			return cloneDist(d), nil
		}
	}
	return nil, ErrDistributionNotFound
}

func (f *fakeDistStore) FindDistributionByConfirmIdempotencyKey(_ context.Context, key string) (*StockDistribution, error) {
	for _, d := range f.dists {
		if d.ConfirmIdempotencyKey != nil && *d.ConfirmIdempotencyKey == key {
			return cloneDist(d), nil
		}
	}
	return nil, ErrDistributionNotFound
}

func (f *fakeDistStore) ListDistributions(_ context.Context, params ListDistributionsParams) ([]StockDistribution, int64, error) {
	var out []StockDistribution
	for _, d := range f.dists {
		if params.InTransitOnly && d.Status != DistributionStatusDelivered {
			continue
		}
		if params.Status != nil && d.Status != *params.Status {
			continue
		}
		out = append(out, *cloneDist(d))
	}
	return out, int64(len(out)), nil
}

func (f *fakeDistStore) CountActiveDistributionsByRequestID(_ context.Context, requestID string) (int64, error) {
	var cnt int64
	for _, d := range f.dists {
		if d.DistributionRequestID != nil && *d.DistributionRequestID == requestID && d.Status != DistributionStatusCancelled {
			cnt++
		}
	}
	return cnt, nil
}

func (f *fakeDistStore) UpdateDistributionStatus(_ context.Context, dist *StockDistribution) error {
	f.dists[dist.ID] = cloneDist(dist)
	return nil
}

func (f *fakeDistStore) UpdateDistributionDelivered(_ context.Context, dist *StockDistribution) error {
	f.dists[dist.ID] = cloneDist(dist)
	return nil
}

func (f *fakeDistStore) UpdateDistributionConfirmed(_ context.Context, dist *StockDistribution) error {
	f.dists[dist.ID] = cloneDist(dist)
	return nil
}

func (f *fakeDistStore) UpdateDistributionRejected(_ context.Context, dist *StockDistribution) error {
	f.dists[dist.ID] = cloneDist(dist)
	return nil
}

type fakeDistStorageChecker struct{}

func (fakeDistStorageChecker) GetStorageInfo(_ context.Context, id string) (*StorageInfo, error) {
	if id == "virtual-transit" {
		return &StorageInfo{ID: id, Name: "Lokasi Virtual Transit Distribusi", Type: enums.StorageTypeVirtual, IsVirtualStorage: true}, nil
	}
	return &StorageInfo{ID: id, Name: id, Type: enums.StorageTypeCentral}, nil
}

func (fakeDistStorageChecker) GetVirtualTransitStorage(_ context.Context) (*StorageInfo, error) {
	return &StorageInfo{ID: "virtual-transit", Name: "Lokasi Virtual Transit Distribusi", Type: enums.StorageTypeVirtual, IsVirtualStorage: true}, nil
}

func seedBatch(f *fakeDistStore, storageID, itemID, batchNo, expDate string, qty, reserved, hna, cost int64) {
	bal, _ := f.FindOrCreateBalanceForUpdate(context.Background(), storageID, itemID, "SEED")
	bal.Quantity = bal.Quantity.Add(decimal.NewFromInt(qty))
	bal.ReservedQuantity = bal.ReservedQuantity.Add(decimal.NewFromInt(reserved))
	_ = f.UpdateBalance(context.Background(), bal)

	exp, _ := time.Parse("2006-01-02", expDate)
	bt := &StockBatch{
		ID:             uuid.NewV7().String(),
		StockBalanceID: bal.ID,
		BatchNumber:    batchNo,
		ExpiredDate:    exp,
		Quantity:       decimal.NewFromInt(qty),
		HNA:            decimal.NewFromInt(hna),
		PurchasePrice:  decimal.NewFromInt(cost),
		IsActive:       true,
	}
	f.batches[bt.ID] = bt
}

func newTestDistService(store *fakeDistStore, makerChecker bool) Service {
	return NewService(store,
		WithOpsRepository(store),
		WithDistributionRepository(store),
		WithCatalogReader(fakeInvCatalog{}),
		WithStorageChecker(fakeDistStorageChecker{}),
		WithMakerChecker(makerChecker),
	)
}

func strPtr(s string) *string { return &s }

func TestDistribution_FullNormalWorkflowWithVirtualTransit(t *testing.T) {
	store := newFakeDistStore()
	seedBatch(store, "gudang-utama", "obat-1", "B-EARLY", "2027-01-15", 10, 0, 1200, 1000)
	seedBatch(store, "gudang-utama", "obat-1", "B-LATE", "2027-06-30", 20, 0, 1200, 1000)

	svc := newTestDistService(store, true)
	ctx := context.Background()

	// 1. Unit creates request (OPEN -> PROPOSED)
	req, err := svc.CreateDistributionRequest(ctx, CreateDistributionRequestPayload{
		FromStorageID: "gudang-utama",
		ToStorageID:   "poli-umum",
		RequestDate:   "2026-12-24",
		Priority:      TransferPriorityUrgent,
		Notes:         strPtr("Stok rutin poli umum"),
		Items:         []DistributionRequestItemInput{{ItemID: "obat-1", RequestedQty: decimal.NewFromInt(15)}},
	}, "perawat-poli")
	if err != nil || req.Status != DistributionRequestStatusOpen {
		t.Fatalf("CreateDistributionRequest failed: res=%+v err=%v", req, err)
	}
	req, err = svc.ProposeDistributionRequest(ctx, req.ID, "perawat-poli")
	if err != nil || req.Status != DistributionRequestStatusProposed {
		t.Fatalf("ProposeDistributionRequest failed: res=%+v err=%v", req, err)
	}

	// 2. Warehouse creates distribution from request (auto-FEFO splits 10 B-EARLY + 5 B-LATE)
	dist, err := svc.CreateDistribution(ctx, CreateDistributionPayload{
		DistributionRequestID: &req.ID,
		DistributionDate:      "2026-12-24",
	}, "staf-gudang")
	if err != nil || dist.Status != DistributionStatusOpen {
		t.Fatalf("CreateDistribution failed: res=%+v err=%v", dist, err)
	}
	if len(dist.Items) != 2 {
		t.Fatalf("expected 2 FEFO split lines, got %d", len(dist.Items))
	}
	reqAfterCreate, _ := svc.GetDistributionRequestByID(ctx, req.ID)
	if reqAfterCreate.Status != DistributionRequestStatusProcessed {
		t.Fatalf("expected request PROCESSED, got %s", reqAfterCreate.Status)
	}

	// 3. Warehouse approves (maker-checker enforced)
	if _, err := svc.ApproveDistribution(ctx, dist.ID, "staf-gudang"); !errors.Is(err, ErrDistributionMakerChecker) {
		t.Fatalf("expected ErrDistributionMakerChecker, got %v", err)
	}
	dist, err = svc.ApproveDistribution(ctx, dist.ID, "kepala-gudang")
	if err != nil || dist.Status != DistributionStatusApproved {
		t.Fatalf("ApproveDistribution failed: res=%+v err=%v", dist, err)
	}

	// 4. Warehouse delivers -> stock moves gudang-utama (30->15) -> virtual-transit (0->15)
	dist, err = svc.DeliverDistribution(ctx, dist.ID, DeliverDistributionPayload{IdempotencyKey: "del-1"}, "staf-gudang")
	if err != nil || dist.Status != DistributionStatusDelivered {
		t.Fatalf("DeliverDistribution failed: res=%+v err=%v", dist, err)
	}
	// Idempotent replay
	if dReplay, err := svc.DeliverDistribution(ctx, dist.ID, DeliverDistributionPayload{IdempotencyKey: "del-1"}, "staf-gudang"); err != nil || dReplay.ID != dist.ID {
		t.Fatalf("DeliverDistribution replay failed: err=%v", err)
	}

	srcBal, _ := store.FindBalanceForUpdate(ctx, "gudang-utama", "obat-1")
	virtBal, _ := store.FindBalanceForUpdate(ctx, "virtual-transit", "obat-1")
	if !srcBal.Quantity.Equal(decimal.NewFromInt(15)) || !virtBal.Quantity.Equal(decimal.NewFromInt(15)) {
		t.Fatalf("expected src=15 virt=15 after deliver, got src=%s virt=%s", srcBal.Quantity, virtBal.Quantity)
	}
	reqAfterDeliver, _ := svc.GetDistributionRequestByID(ctx, req.ID)
	if reqAfterDeliver.Status != DistributionRequestStatusClosed {
		t.Fatalf("expected request CLOSED after full delivery, got %s", reqAfterDeliver.Status)
	}

	// 5. Deliverer cannot confirm own delivery (maker-checker)
	if _, err := svc.ConfirmDistribution(ctx, dist.ID, ConfirmDistributionPayload{IdempotencyKey: "cfm-bad"}, "staf-gudang"); !errors.Is(err, ErrDistributionReceiverSameAsDeliverer) {
		t.Fatalf("expected ErrDistributionReceiverSameAsDeliverer, got %v", err)
	}

	// 6. Receiving unit confirms full receipt -> virtual-transit (15->0) -> poli-umum (0->15)
	dist, err = svc.ConfirmDistribution(ctx, dist.ID, ConfirmDistributionPayload{IdempotencyKey: "cfm-1"}, "perawat-poli")
	if err != nil || dist.Status != DistributionStatusConfirmed || dist.HasDiscrepancy {
		t.Fatalf("ConfirmDistribution failed: res=%+v err=%v", dist, err)
	}
	virtBal, _ = store.FindBalanceForUpdate(ctx, "virtual-transit", "obat-1")
	dstBal, _ := store.FindBalanceForUpdate(ctx, "poli-umum", "obat-1")
	if !virtBal.Quantity.IsZero() || !dstBal.Quantity.Equal(decimal.NewFromInt(15)) {
		t.Fatalf("expected virt=0 dst=15 after confirm, got virt=%s dst=%s", virtBal.Quantity, dstBal.Quantity)
	}
	reqAfterConfirm, _ := svc.GetDistributionRequestByID(ctx, req.ID)
	if !reqAfterConfirm.Items[0].ConfirmedQty.Equal(decimal.NewFromInt(15)) {
		t.Fatalf("expected request confirmed_qty=15, got %s", reqAfterConfirm.Items[0].ConfirmedQty)
	}
}

func TestDistribution_PartialReceiptDiscrepancyAndFullReject(t *testing.T) {
	store := newFakeDistStore()
	seedBatch(store, "gudang-utama", "obat-1", "B-01", "2027-05-01", 50, 0, 1000, 800)

	svc := newTestDistService(store, false)
	ctx := context.Background()

	// Direct push distribution #1: 20 units, unit confirms 15 -> 5 auto-returned to source
	d1, err := svc.CreateDistribution(ctx, CreateDistributionPayload{
		FromStorageID:    "gudang-utama",
		ToStorageID:      "depo-igd",
		DistributionDate: "2026-12-24",
		Items:            []DistributionItemInput{{ItemID: "obat-1", BatchNumber: "B-01", ExpiredDate: "2027-05-01", DispatchedQty: decimal.NewFromInt(20)}},
	}, "staf-gudang")
	if err != nil {
		t.Fatalf("CreateDistribution direct failed: %v", err)
	}
	_, _ = svc.ApproveDistribution(ctx, d1.ID, "kepala-gudang")
	d1, _ = svc.DeliverDistribution(ctx, d1.ID, DeliverDistributionPayload{IdempotencyKey: "d1-del"}, "staf-gudang")

	// Missing discrepancy reason fails
	if _, err := svc.ConfirmDistribution(ctx, d1.ID, ConfirmDistributionPayload{
		IdempotencyKey: "d1-cfm-noreason",
		Items:          []ConfirmDistributionItemInput{{ID: d1.Items[0].ID, ReceivedQty: decimal.NewFromInt(15)}},
	}, "petugas-igd"); !errors.Is(err, ErrDistributionDiscrepancyReasonReq) {
		t.Fatalf("expected ErrDistributionDiscrepancyReasonReq, got %v", err)
	}

	// Partial confirm with note succeeds
	d1, err = svc.ConfirmDistribution(ctx, d1.ID, ConfirmDistributionPayload{
		IdempotencyKey: "d1-cfm",
		Notes:          strPtr("5 box kemasan penyok dikembalikan"),
		Items:          []ConfirmDistributionItemInput{{ID: d1.Items[0].ID, ReceivedQty: decimal.NewFromInt(15)}},
	}, "petugas-igd")
	if err != nil || !d1.HasDiscrepancy {
		t.Fatalf("partial confirm failed: res=%+v err=%v", d1, err)
	}
	// Cross-action conflict reusing confirm idempotency key on reject
	if _, err := svc.RejectDistribution(ctx, d1.ID, RejectDistributionPayload{IdempotencyKey: "d1-cfm", Reason: "Test"}, "petugas-igd"); !errors.Is(err, ErrDuplicateIdempotencyKey) {
		t.Fatalf("expected ErrDuplicateIdempotencyKey on cross-action replay, got %v", err)
	}

	srcBal, _ := store.FindBalanceForUpdate(ctx, "gudang-utama", "obat-1")
	virtBal, _ := store.FindBalanceForUpdate(ctx, "virtual-transit", "obat-1")
	dstBal, _ := store.FindBalanceForUpdate(ctx, "depo-igd", "obat-1")
	if !srcBal.Quantity.Equal(decimal.NewFromInt(35)) || !virtBal.Quantity.IsZero() || !dstBal.Quantity.Equal(decimal.NewFromInt(15)) {
		t.Fatalf("expected src=35 virt=0 dst=15, got src=%s virt=%s dst=%s", srcBal.Quantity, virtBal.Quantity, dstBal.Quantity)
	}

	// Distribution #2: 10 units fully rejected -> all 10 returned to source (35 -> 35)
	d2, _ := svc.CreateDistribution(ctx, CreateDistributionPayload{
		FromStorageID:    "gudang-utama",
		ToStorageID:      "depo-igd",
		DistributionDate: "2026-12-24",
		Items:            []DistributionItemInput{{ItemID: "obat-1", DispatchedQty: decimal.NewFromInt(10)}},
	}, "staf-gudang")
	_, _ = svc.ApproveDistribution(ctx, d2.ID, "kepala-gudang")
	d2, _ = svc.DeliverDistribution(ctx, d2.ID, DeliverDistributionPayload{IdempotencyKey: "d2-del"}, "staf-gudang")
	d2, err = svc.RejectDistribution(ctx, d2.ID, RejectDistributionPayload{IdempotencyKey: "d2-rej", Reason: "Salah kirim jenis obat"}, "petugas-igd")
	if err != nil || d2.Status != DistributionStatusRejected {
		t.Fatalf("RejectDistribution failed: res=%+v err=%v", d2, err)
	}
	srcBal, _ = store.FindBalanceForUpdate(ctx, "gudang-utama", "obat-1")
	virtBal, _ = store.FindBalanceForUpdate(ctx, "virtual-transit", "obat-1")
	dstBal, _ = store.FindBalanceForUpdate(ctx, "depo-igd", "obat-1")
	if !srcBal.Quantity.Equal(decimal.NewFromInt(35)) || !virtBal.Quantity.IsZero() || !dstBal.Quantity.Equal(decimal.NewFromInt(15)) {
		t.Fatalf("expected src=35 virt=0 dst=15 after reject, got src=%s virt=%s dst=%s", srcBal.Quantity, virtBal.Quantity, dstBal.Quantity)
	}
}

func TestDistribution_MultiShipmentCancelRevertAndReservedGuard(t *testing.T) {
	store := newFakeDistStore()
	// Physical 30, reserved 5 -> available 25
	seedBatch(store, "gudang-utama", "obat-1", "B-01", "2027-08-01", 30, 5, 1000, 800)
	svc := newTestDistService(store, false)
	ctx := context.Background()

	req, _ := svc.CreateDistributionRequest(ctx, CreateDistributionRequestPayload{
		FromStorageID: "gudang-utama",
		ToStorageID:   "depo-ranap",
		RequestDate:   "2026-12-24",
		Items:         []DistributionRequestItemInput{{ItemID: "obat-1", RequestedQty: decimal.NewFromInt(24)}},
	}, "perawat")
	req, _ = svc.ProposeDistributionRequest(ctx, req.ID, "perawat")

	// Creating draft distribution transitions request to PROCESSED; cancelling it reverts to PROPOSED
	draft, err := svc.CreateDistribution(ctx, CreateDistributionPayload{
		DistributionRequestID: &req.ID,
		DistributionDate:      "2026-12-24",
		Items:                 []DistributionItemInput{{ItemID: "obat-1", DispatchedQty: decimal.NewFromInt(10)}},
	}, "staf-gudang")
	if err != nil {
		t.Fatalf("CreateDistribution failed: %v", err)
	}
	if _, err := svc.CancelDistribution(ctx, draft.ID, "Salah draft", "staf-gudang"); err != nil {
		t.Fatalf("CancelDistribution failed: %v", err)
	}
	reqReverted, _ := svc.GetDistributionRequestByID(ctx, req.ID)
	if reqReverted.Status != DistributionRequestStatusProposed {
		t.Fatalf("expected request reverted to PROPOSED, got %s", reqReverted.Status)
	}

	// Reserved guard: trying to distribute 26 when available is 25 fails
	if _, err := svc.CreateDistribution(ctx, CreateDistributionPayload{
		FromStorageID:    "gudang-utama",
		ToStorageID:      "depo-ranap",
		DistributionDate: "2026-12-24",
		Items:            []DistributionItemInput{{ItemID: "obat-1", DispatchedQty: decimal.NewFromInt(26)}},
	}, "staf-gudang"); !errors.Is(err, ErrInsufficientStock) {
		t.Fatalf("expected ErrInsufficientStock due to reserved qty, got %v", err)
	}

	// Partial delivery #1 (14 units) -> request stays PROCESSED
	d1, _ := svc.CreateDistribution(ctx, CreateDistributionPayload{
		DistributionRequestID: &req.ID,
		DistributionDate:      "2026-12-24",
		Items:                 []DistributionItemInput{{ItemID: "obat-1", DispatchedQty: decimal.NewFromInt(14)}},
	}, "staf-gudang")
	_, _ = svc.ApproveDistribution(ctx, d1.ID, "kepala")
	_, _ = svc.DeliverDistribution(ctx, d1.ID, DeliverDistributionPayload{IdempotencyKey: "ms-1"}, "staf-gudang")
	reqMid, _ := svc.GetDistributionRequestByID(ctx, req.ID)
	if reqMid.Status != DistributionRequestStatusProcessed {
		t.Fatalf("expected request PROCESSED after partial delivery, got %s", reqMid.Status)
	}

	// Delivery #2 (remaining 10 units) -> request auto-CLOSED
	d2, _ := svc.CreateDistribution(ctx, CreateDistributionPayload{
		DistributionRequestID: &req.ID,
		DistributionDate:      "2026-12-24",
	}, "staf-gudang")
	_, _ = svc.ApproveDistribution(ctx, d2.ID, "kepala")
	_, _ = svc.DeliverDistribution(ctx, d2.ID, DeliverDistributionPayload{IdempotencyKey: "ms-2"}, "staf-gudang")
	reqDone, _ := svc.GetDistributionRequestByID(ctx, req.ID)
	if reqDone.Status != DistributionRequestStatusClosed {
		t.Fatalf("expected request CLOSED after remaining delivery, got %s", reqDone.Status)
	}
}

func TestDistribution_HTTPHandlerStatusCodes(t *testing.T) {
	gin.SetMode(gin.TestMode)
	store := newFakeDistStore()
	svc := newTestDistService(store, false)
	h := NewHandler(svc)

	router := gin.New()
	api := router.Group("/inventory")
	api.POST("/distribution-requests", h.CreateDistributionRequest)
	api.GET("/distribution-requests/:id", h.GetDistributionRequestByID)
	api.POST("/distributions/:id/deliver", h.DeliverDistribution)

	// 201 Created
	body, _ := json.Marshal(CreateDistributionRequestPayload{
		FromStorageID: "gudang-utama",
		ToStorageID:   "poli-anak",
		RequestDate:   "2026-12-24",
		Items:         []DistributionRequestItemInput{{ItemID: "obat-1", RequestedQty: decimal.NewFromInt(5)}},
	})
	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/inventory/distribution-requests", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	router.ServeHTTP(w, req)
	if w.Code != http.StatusCreated {
		t.Fatalf("expected 201, got %d body=%s", w.Code, w.Body.String())
	}

	// 400 Same storage
	badBody, _ := json.Marshal(CreateDistributionRequestPayload{
		FromStorageID: "gudang-utama",
		ToStorageID:   "gudang-utama",
		RequestDate:   "2026-12-24",
		Items:         []DistributionRequestItemInput{{ItemID: "obat-1", RequestedQty: decimal.NewFromInt(5)}},
	})
	w = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "/inventory/distribution-requests", bytes.NewReader(badBody))
	req.Header.Set("Content-Type", "application/json")
	router.ServeHTTP(w, req)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", w.Code)
	}

	// 404 Not found
	w = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/inventory/distribution-requests/tidak-ada", nil)
	router.ServeHTTP(w, req)
	if w.Code != http.StatusNotFound {
		t.Fatalf("expected 404, got %d", w.Code)
	}

	// 422 Virtual storage rejected
	virtBody, _ := json.Marshal(CreateDistributionRequestPayload{
		FromStorageID: "virtual-transit",
		ToStorageID:   "poli-anak",
		RequestDate:   "2026-12-24",
		Items:         []DistributionRequestItemInput{{ItemID: "obat-1", RequestedQty: decimal.NewFromInt(5)}},
	})
	w = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "/inventory/distribution-requests", bytes.NewReader(virtBody))
	req.Header.Set("Content-Type", "application/json")
	router.ServeHTTP(w, req)
	if w.Code != http.StatusUnprocessableEntity {
		t.Fatalf("expected 422 for virtual storage, got %d", w.Code)
	}
}

func TestDistribution_RejectReopensClosedDRQ(t *testing.T) {
	store := newFakeDistStore()
	seedBatch(store, "gudang-utama", "obat-1", "B-1", "2027-06-30", 50, 0, 1200, 1000)
	svc := newTestDistService(store, true)
	ctx := context.Background()

	req, err := svc.CreateDistributionRequest(ctx, CreateDistributionRequestPayload{
		FromStorageID: "gudang-utama",
		ToStorageID:   "poli-anak",
		RequestDate:   "2026-12-25",
		Items:         []DistributionRequestItemInput{{ItemID: "obat-1", RequestedQty: decimal.NewFromInt(10)}},
	}, "unit-a")
	if err != nil {
		t.Fatal(err)
	}
	_, _ = svc.ProposeDistributionRequest(ctx, req.ID, "unit-a")

	dist, err := svc.CreateDistribution(ctx, CreateDistributionPayload{
		DistributionRequestID: &req.ID,
		DistributionDate:      "2026-12-25",
	}, "gudang-1")
	if err != nil {
		t.Fatal(err)
	}
	_, _ = svc.ApproveDistribution(ctx, dist.ID, "kepala-gudang")
	if _, err := svc.DeliverDistribution(ctx, dist.ID, DeliverDistributionPayload{IdempotencyKey: "rej-drq-del-1"}, "gudang-1"); err != nil {
		t.Fatal(err)
	}

	drqClosed, _ := svc.GetDistributionRequestByID(ctx, req.ID)
	if drqClosed.Status != DistributionRequestStatusClosed {
		t.Fatalf("expected DRQ CLOSED after full delivery, got %s", drqClosed.Status)
	}

	if _, err := svc.RejectDistribution(ctx, dist.ID, RejectDistributionPayload{
		IdempotencyKey: "rej-drq-1",
		Reason:         "Salah kirim obat",
	}, "unit-a"); err != nil {
		t.Fatal(err)
	}

	drqAfter, _ := svc.GetDistributionRequestByID(ctx, req.ID)
	if drqAfter.Status != DistributionRequestStatusProcessed {
		t.Fatalf("expected DRQ reopened to PROCESSED after full reject, got %s", drqAfter.Status)
	}
	if !drqAfter.Items[0].DeliveredQty.Equal(decimal.Zero) {
		t.Fatalf("expected DeliveredQty=0 after full reject, got %s", drqAfter.Items[0].DeliveredQty.String())
	}
	if !drqAfter.Items[0].RemainingQty.Equal(decimal.NewFromInt(10)) {
		t.Fatalf("expected RemainingQty=10 after full reject, got %s", drqAfter.Items[0].RemainingQty.String())
	}
}

func TestDistribution_PartialConfirmReopensDRQAndRejectsInvalidItemIDs(t *testing.T) {
	store := newFakeDistStore()
	seedBatch(store, "gudang-utama", "obat-1", "B-1", "2027-06-30", 50, 0, 1200, 1000)
	svc := newTestDistService(store, true)
	ctx := context.Background()

	req, _ := svc.CreateDistributionRequest(ctx, CreateDistributionRequestPayload{
		FromStorageID: "gudang-utama",
		ToStorageID:   "poli-anak",
		RequestDate:   "2026-12-25",
		Items:         []DistributionRequestItemInput{{ItemID: "obat-1", RequestedQty: decimal.NewFromInt(10)}},
	}, "unit-a")
	_, _ = svc.ProposeDistributionRequest(ctx, req.ID, "unit-a")
	dist, _ := svc.CreateDistribution(ctx, CreateDistributionPayload{
		DistributionRequestID: &req.ID,
		DistributionDate:      "2026-12-25",
	}, "gudang-1")
	_, _ = svc.ApproveDistribution(ctx, dist.ID, "kepala-gudang")
	delivered, err := svc.DeliverDistribution(ctx, dist.ID, DeliverDistributionPayload{IdempotencyKey: "pc-del-1"}, "gudang-1")
	if err != nil {
		t.Fatal(err)
	}

	// Unknown item line ID must be rejected
	if _, err := svc.ConfirmDistribution(ctx, dist.ID, ConfirmDistributionPayload{
		IdempotencyKey: "pc-bad-1",
		Items:          []ConfirmDistributionItemInput{{ID: "id-asing", ReceivedQty: decimal.Zero}},
	}, "unit-a"); !errors.Is(err, ErrDistributionInvalidReceiveQty) {
		t.Fatalf("unknown line ID: got %v, want ErrDistributionInvalidReceiveQty", err)
	}

	// Duplicate item line ID must be rejected
	lineID := delivered.Items[0].ID
	if _, err := svc.ConfirmDistribution(ctx, dist.ID, ConfirmDistributionPayload{
		IdempotencyKey: "pc-dup-1",
		Items: []ConfirmDistributionItemInput{
			{ID: lineID, ReceivedQty: decimal.NewFromInt(6)},
			{ID: lineID, ReceivedQty: decimal.NewFromInt(6)},
		},
	}, "unit-a"); !errors.Is(err, ErrDistributionInvalidReceiveQty) {
		t.Fatalf("duplicate line ID: got %v, want ErrDistributionInvalidReceiveQty", err)
	}

	// Partial confirm: 6 received, 4 returned -> DRQ reopens to PROCESSED with DeliveredQty=6, ConfirmedQty=6, RemainingQty=4
	reason := "4 rusak di perjalanan"
	if _, err := svc.ConfirmDistribution(ctx, dist.ID, ConfirmDistributionPayload{
		IdempotencyKey: "pc-ok-1",
		Notes:          &reason,
		Items:          []ConfirmDistributionItemInput{{ID: lineID, ReceivedQty: decimal.NewFromInt(6)}},
	}, "unit-a"); err != nil {
		t.Fatal(err)
	}

	drqAfter, _ := svc.GetDistributionRequestByID(ctx, req.ID)
	if drqAfter.Status != DistributionRequestStatusProcessed {
		t.Fatalf("expected DRQ reopened to PROCESSED after partial confirm, got %s", drqAfter.Status)
	}
	if !drqAfter.Items[0].DeliveredQty.Equal(decimal.NewFromInt(6)) || !drqAfter.Items[0].ConfirmedQty.Equal(decimal.NewFromInt(6)) {
		t.Fatalf("unexpected DRQ qty after partial confirm: %+v", drqAfter.Items[0])
	}
	if !drqAfter.Items[0].RemainingQty.Equal(decimal.NewFromInt(4)) {
		t.Fatalf("expected RemainingQty=4, got %s", drqAfter.Items[0].RemainingQty.String())
	}
}

func TestDistribution_CostRedactionByPermission(t *testing.T) {
	gin.SetMode(gin.TestMode)
	store := newFakeDistStore()
	seedBatch(store, "gudang-utama", "obat-1", "B-1", "2027-06-30", 20, 0, 1500, 1000)
	svc := newTestDistService(store, false)
	h := NewHandler(svc)

	dist, err := svc.CreateDistribution(context.Background(), CreateDistributionPayload{
		FromStorageID:    "gudang-utama",
		ToStorageID:      "poli-anak",
		DistributionDate: "2026-12-25",
		Items:            []DistributionItemInput{{ItemID: "obat-1", DispatchedQty: decimal.NewFromInt(5)}},
	}, "gudang-1")
	if err != nil {
		t.Fatal(err)
	}

	callWithPerms := func(perms []string) map[string]any {
		r := gin.New()
		r.Use(func(c *gin.Context) {
			c.Set(middleware.ContextUserRole, "STAFF")
			c.Set(middleware.ContextUserPermissions, perms)
			c.Next()
		})
		r.GET("/distributions/:id", h.GetDistributionByID)
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/distributions/"+dist.ID, nil))
		if w.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d body=%s", w.Code, w.Body.String())
		}
		var env map[string]any
		if err := json.Unmarshal(w.Body.Bytes(), &env); err != nil {
			t.Fatal(err)
		}
		return env["data"].(map[string]any)["items"].([]any)[0].(map[string]any)
	}

	// Caller with only confirm permission must NOT see unit_cost or unit_hna
	confirmItem := callWithPerms([]string{"inventory:distribution:confirm"})
	if _, exists := confirmItem["unit_cost"]; exists {
		t.Fatalf("expected unit_cost redacted for confirm-only caller, got %v", confirmItem["unit_cost"])
	}
	if _, exists := confirmItem["unit_hna"]; exists {
		t.Fatalf("expected unit_hna redacted for confirm-only caller, got %v", confirmItem["unit_hna"])
	}

	// Caller with inventory:read MUST see unit_cost and unit_hna
	readerItem := callWithPerms([]string{"inventory:read"})
	if _, exists := readerItem["unit_cost"]; !exists {
		t.Fatalf("expected unit_cost visible for inventory:read caller")
	}
	if _, exists := readerItem["unit_hna"]; !exists {
		t.Fatalf("expected unit_hna visible for inventory:read caller")
	}
}

package receipt

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"hosim-go/internal/audit"
	"hosim-go/internal/database"
	"hosim-go/internal/procurement"
	"hosim-go/internal/procurement/purchaseorder"
	"hosim-go/internal/procurement/supplier"
	"hosim-go/pkg/enums"

	"github.com/shopspring/decimal"
)

const defaultGRIRCOACode = "2119"

// GRNItemForMatch adalah snapshot baris GRN yang diekspos ke modul invoice untuk 3-way matching.
type GRNItemForMatch struct {
	GRNItemID        string
	GRNID            string
	GRNNumber        string
	GRNStatus        DocStatus
	SupplierID       string
	POItemID         string
	ItemID           string
	ReceivedQty      decimal.Decimal
	InvoicedQty      decimal.Decimal
	RemainingQty     decimal.Decimal
	UnitPrice        decimal.Decimal
	DiscountAmount   decimal.Decimal
	TaxAmount        decimal.Decimal
	LineTotal        decimal.Decimal
	IsTaxCapitalized bool
	GRIRCOACode      string
}

// InvoiceMatchAllocation merepresentasikan konsumsi/pelepasan kuantitas GRN oleh faktur PBF.
type InvoiceMatchAllocation struct {
	GRNItemID string
	Quantity  decimal.Decimal
}

// InvoiceMatchPort adalah kontrak sempit yang diekspos receipt ke modul invoice.
type InvoiceMatchPort interface {
	GetGRNItemForMatch(ctx context.Context, grnItemID string) (*GRNItemForMatch, error)
	ConsumeGRNItemInvoicedQty(ctx context.Context, items []InvoiceMatchAllocation) error
	ReleaseGRNItemInvoicedQty(ctx context.Context, items []InvoiceMatchAllocation) error
}

// Service mengelola Goods Receipt (GRN) dan Purchase Return (Jalur B).
type Service interface {
	InvoiceMatchPort
	CreateGRNDraft(ctx context.Context, req CreateGRNRequest, actor string) (*GRNResponse, error)
	GetGRNByID(ctx context.Context, id string) (*GRNResponse, error)
	ListGRNs(ctx context.Context, params ListParams) ([]GRNResponse, int64, error)
	PostGRN(ctx context.Context, id string, idempotencyKey string, actor string) (*GRNResponse, error)
	CancelGRN(ctx context.Context, id string, reason string, actor string) (*GRNResponse, error)

	CreateReturnDraft(ctx context.Context, req CreateReturnRequest, actor string) (*ReturnResponse, error)
	GetReturnByID(ctx context.Context, id string) (*ReturnResponse, error)
	ListReturns(ctx context.Context, params ListParams) ([]ReturnResponse, int64, error)
	PostReturn(ctx context.Context, id string, idempotencyKey string, actor string) (*ReturnResponse, error)
	CancelReturn(ctx context.Context, id string, reason string, actor string) (*ReturnResponse, error)
}

// ServiceOption mengonfigurasi dependensi opsional untuk Receipt Service.
type ServiceOption func(*service)

// WithTransactionManager menyuntikkan TransactionManager untuk transaksi DB atomik.
func WithTransactionManager(tm database.TransactionManager) ServiceOption {
	return func(s *service) { s.txManager = tm }
}

// WithAuditWriter menyuntikkan AuditWriter untuk pencatatan jejak audit GRN & Retur.
func WithAuditWriter(aw audit.AuditWriter) ServiceOption {
	return func(s *service) { s.auditWriter = aw }
}

type service struct {
	repo            Repository
	poPort          purchaseorder.ReceiptOrderPort
	supplierReader  supplier.Reader
	catalogReader   procurement.CatalogItemReader
	storageReader   procurement.StorageReader
	inventoryPort   procurement.InventoryStockPort
	journalPort     procurement.AccountingJournalPort
	accountVerifier procurement.AccountVerifier
	txManager       database.TransactionManager
	auditWriter     audit.AuditWriter
}

// NewService membuat instance Service Goods Receipt & Purchase Return.
func NewService(
	repo Repository,
	poPort purchaseorder.ReceiptOrderPort,
	supplierReader supplier.Reader,
	catalogReader procurement.CatalogItemReader,
	storageReader procurement.StorageReader,
	inventoryPort procurement.InventoryStockPort,
	journalPort procurement.AccountingJournalPort,
	accountVerifier procurement.AccountVerifier,
	opts ...ServiceOption,
) Service {
	s := &service{
		repo:            repo,
		poPort:          poPort,
		supplierReader:  supplierReader,
		catalogReader:   catalogReader,
		storageReader:   storageReader,
		inventoryPort:   inventoryPort,
		journalPort:     journalPort,
		accountVerifier: accountVerifier,
	}
	for _, opt := range opts {
		if opt != nil {
			opt(s)
		}
	}
	return s
}

func (s *service) runInTx(ctx context.Context, fn func(txCtx context.Context) error) error {
	if s.txManager != nil {
		return s.txManager.WithTx(ctx, fn)
	}
	return fn(ctx)
}

func (s *service) writeAudit(ctx context.Context, operator, action, resourceType, resourceID string, before, after any) error {
	if s.auditWriter == nil {
		return nil
	}
	actor := audit.ResolveActor(ctx, operator)
	return s.auditWriter.Write(ctx, audit.AuditEntry{
		ActorID:       actor.ActorID,
		ActorUsername: actor.ActorUsername,
		ActorRole:     actor.ActorRole,
		Action:        action,
		ResourceType:  resourceType,
		ResourceID:    resourceID,
		Before:        before,
		After:         after,
		CorrelationID: actor.CorrelationID,
		Timestamp:     time.Now().UTC(),
	})
}

func (s *service) resolveLiabilityCOA(ctx context.Context, code string) error {
	if s.accountVerifier == nil {
		return nil
	}
	acc, err := s.accountVerifier.ResolvePostableAccountByCode(ctx, code)
	if err != nil {
		return err
	}
	if acc.AccountType != "" && acc.AccountType != enums.AccountTypeLiability {
		return procurement.ErrInvalidAccountType
	}
	return nil
}

func (s *service) CreateGRNDraft(ctx context.Context, req CreateGRNRequest, actor string) (*GRNResponse, error) {
	if len(req.Items) == 0 {
		return nil, ErrGRNEmptyItems
	}
	receivedDate, err := parseDate(req.ReceivedDate)
	if err != nil {
		return nil, err
	}

	po, err := s.poPort.GetOrderForReceipt(ctx, strings.TrimSpace(req.PurchaseOrderID))
	if err != nil {
		return nil, err
	}
	if po.Status != purchaseorder.POStatusIssued && po.Status != purchaseorder.POStatusPartiallyReceived {
		return nil, purchaseorder.ErrPONotReceivable
	}

	poItemMap := make(map[string]purchaseorder.OrderItemForReceipt, len(po.Items))
	for _, it := range po.Items {
		poItemMap[it.POItemID] = it
	}

	storageID := trimPtr(req.StorageID)
	if storageID == nil {
		storageID = po.TargetStorageID
	}

	grirCode := strings.TrimSpace(req.GRIRCOACode)
	if grirCode == "" {
		grirCode = defaultGRIRCOACode
	}
	if err := s.resolveLiabilityCOA(ctx, grirCode); err != nil {
		return nil, err
	}

	items := make([]GoodsReceiptItem, 0, len(req.Items))
	itemCache := make(map[string]*procurement.CatalogItemInfo, len(req.Items))
	receivedByPOItem := make(map[string]decimal.Decimal, len(req.Items))
	subtotal := decimal.Zero
	discTotal := decimal.Zero
	taxTotal := decimal.Zero
	grandTotal := decimal.Zero
	hasStockItem := false

	for _, ri := range req.Items {
		if !ri.ReceivedQty.IsPositive() {
			return nil, ErrInvalidQuantity
		}
		poItemID := strings.TrimSpace(ri.POItemID)
		poIt, ok := poItemMap[poItemID]
		if !ok {
			return nil, purchaseorder.ErrPOItemNotFound
		}
		receivedByPOItem[poItemID] = receivedByPOItem[poItemID].Add(ri.ReceivedQty)
		if receivedByPOItem[poItemID].GreaterThan(poIt.RemainingQty) {
			return nil, purchaseorder.ErrPOOverReceive
		}

		catItem, cached := itemCache[poIt.ItemID]
		if !cached {
			catItem, err = s.catalogReader.GetPurchasableItem(ctx, poIt.ItemID)
			if err != nil {
				return nil, err
			}
			itemCache[poIt.ItemID] = catItem
		}

		var batchPtr *string
		var expPtr *time.Time
		if catItem.ItemType == enums.ItemTypeMedication || catItem.ItemType == enums.ItemTypeGeneral {
			hasStockItem = true
			batchPtr = trimPtr(ri.BatchNumber)
			expPtr, err = parseOptionalDate(ri.ExpiredDate)
			if err != nil {
				return nil, err
			}
			if batchPtr == nil || expPtr == nil {
				return nil, procurement.ErrBatchAndExpiryRequired
			}
		} else {
			batchPtr = trimPtr(ri.BatchNumber)
			expPtr, err = parseOptionalDate(ri.ExpiredDate)
			if err != nil {
				return nil, err
			}
		}

		gross := ri.ReceivedQty.Mul(poIt.UnitPrice).Round(2)
		discAmt := decimal.Zero
		if poIt.DiscountPercent.IsPositive() {
			discAmt = gross.Mul(poIt.DiscountPercent).Div(decimal.NewFromInt(100)).Round(2)
		} else if poIt.DiscountAmount.IsPositive() && poIt.OrderedQty.IsPositive() {
			discAmt = poIt.DiscountAmount.Mul(ri.ReceivedQty).Div(poIt.OrderedQty).Round(2)
		}
		if discAmt.GreaterThan(gross) {
			discAmt = gross
		}
		net := gross.Sub(discAmt)
		taxAmt := net.Mul(poIt.TaxPercent).Div(decimal.NewFromInt(100)).Round(2)
		lineTotal := net.Add(taxAmt)

		baseQty := ri.ReceivedQty.Mul(poIt.ConversionFactor)
		invCost := net
		if po.IsTaxCapitalized {
			invCost = lineTotal
		}
		baseHPP := invCost.Div(baseQty).Round(4)

		subtotal = subtotal.Add(gross)
		discTotal = discTotal.Add(discAmt)
		taxTotal = taxTotal.Add(taxAmt)
		grandTotal = grandTotal.Add(lineTotal)

		items = append(items, GoodsReceiptItem{
			POItemID:         poIt.POItemID,
			ItemID:           poIt.ItemID,
			ItemType:         catItem.ItemType,
			UnitID:           poIt.UnitID,
			UnitName:         poIt.UnitName,
			ConversionFactor: poIt.ConversionFactor,
			ReceivedQty:      ri.ReceivedQty,
			BaseQty:          baseQty,
			BatchNumber:      batchPtr,
			ExpiredDate:      expPtr,
			UnitHNA:          poIt.UnitHNA,
			UnitPrice:        poIt.UnitPrice,
			DiscountAmount:   discAmt,
			TaxAmount:        taxAmt,
			LineTotal:        lineTotal,
			BaseHPP:          baseHPP,
			SerialNumber:     trimPtr(ri.SerialNumber),
		})
	}

	if hasStockItem {
		if storageID == nil {
			return nil, ErrGRNStorageRequired
		}
		if s.storageReader != nil {
			st, err := s.storageReader.GetStorageInfo(ctx, *storageID)
			if err != nil {
				return nil, err
			}
			if !st.IsActive || st.Type == enums.StorageTypeVirtual {
				return nil, procurement.ErrStorageNotReceivable
			}
		}
	}

	op := normalizeActor(actor)
	now := time.Now().UTC()
	var grn *GoodsReceipt

	if err := s.runInTx(ctx, func(txCtx context.Context) error {
		grnNum, err := s.repo.NextGRNNumber(txCtx, receivedDate)
		if err != nil {
			return err
		}
		grn = &GoodsReceipt{
			GRNNumber:          grnNum,
			PurchaseOrderID:    po.POID,
			SupplierID:         po.SupplierID,
			StorageID:          storageID,
			DeliveryNoteNumber: strings.TrimSpace(req.DeliveryNoteNumber),
			ReceivedDate:       receivedDate,
			IsTaxCapitalized:   po.IsTaxCapitalized,
			GRIRCOACode:        grirCode,
			Subtotal:           subtotal,
			DiscountAmount:     discTotal,
			TaxAmount:          taxTotal,
			TotalAmount:        grandTotal,
			Status:             DocStatusDraft,
			Notes:              trimPtr(req.Notes),
			CreatedAt:          now,
			CreatedBy:          op,
			UpdatedAt:          now,
			UpdatedBy:          op,
			Items:              items,
		}
		if err := s.repo.CreateGRN(txCtx, grn); err != nil {
			return err
		}
		return s.writeAudit(txCtx, op, "GRN_CREATE", "GOODS_RECEIPT", grn.ID, nil, ToGRNResponse(grn))
	}); err != nil {
		return nil, err
	}

	res := ToGRNResponse(grn)
	return &res, nil
}

func (s *service) GetGRNByID(ctx context.Context, id string) (*GRNResponse, error) {
	grn, err := s.repo.FindGRNByID(ctx, id)
	if err != nil {
		return nil, err
	}
	res := ToGRNResponse(grn)
	return &res, nil
}

func (s *service) ListGRNs(ctx context.Context, params ListParams) ([]GRNResponse, int64, error) {
	rows, total, err := s.repo.ListGRNs(ctx, params)
	if err != nil {
		return nil, 0, err
	}
	res := make([]GRNResponse, len(rows))
	for i := range rows {
		res[i] = ToGRNResponse(&rows[i])
	}
	return res, total, nil
}

func (s *service) PostGRN(ctx context.Context, id string, idempotencyKey string, actor string) (*GRNResponse, error) {
	cleanKey := strings.TrimSpace(idempotencyKey)
	if cleanKey == "" {
		return nil, ErrIdempotencyRequired
	}
	op := normalizeActor(actor)
	var posted *GoodsReceipt

	if err := s.runInTx(ctx, func(txCtx context.Context) error {
		if existing, err := s.repo.FindGRNByIdempotencyKey(txCtx, cleanKey); err == nil && existing != nil {
			if existing.ID == id {
				posted = existing
				return nil
			}
			return procurement.ErrDuplicateIdempotencyKey
		} else if err != nil && !errors.Is(err, ErrGRNNotFound) {
			return err
		}

		grn, err := s.repo.FindGRNByIDForUpdate(txCtx, id)
		if err != nil {
			return err
		}
		if grn.Status == DocStatusPosted {
			if grn.IdempotencyKey != nil && *grn.IdempotencyKey == cleanKey {
				posted = grn
				return nil
			}
			return ErrGRNInvalidTransition
		}
		if grn.Status != DocStatusDraft {
			return ErrGRNInvalidTransition
		}
		before := ToGRNResponse(grn)

		// 1. Kunci PO items dan perbarui received_qty + status PO
		poAllocs := make([]purchaseorder.ReceiptLineAllocation, len(grn.Items))
		for i, it := range grn.Items {
			poAllocs[i] = purchaseorder.ReceiptLineAllocation{
				POItemID:    it.POItemID,
				ReceivedQty: it.ReceivedQty,
			}
		}
		if _, err := s.poPort.ApplyReceiptQuantities(txCtx, purchaseorder.ApplyReceiptCommand{
			POID:  grn.PurchaseOrderID,
			Lines: poAllocs,
			Actor: op,
		}); err != nil {
			return err
		}

		// 2. Pisahkan baris stok vs aset & panggil inventory bila ada item stok
		stockInputs := make([]procurement.StockReceiptLineInput, 0, len(grn.Items))
		stockItemIdx := make([]int, 0, len(grn.Items))
		debitByCOA := make(map[string]decimal.Decimal)

		for i, it := range grn.Items {
			catItem, err := s.catalogReader.GetPurchasableItem(txCtx, it.ItemID)
			if err != nil {
				return err
			}

			if it.ItemType == enums.ItemTypeMedication || it.ItemType == enums.ItemTypeGeneral {
				if it.BatchNumber == nil || it.ExpiredDate == nil {
					return procurement.ErrBatchAndExpiryRequired
				}
				hnaBase := it.UnitHNA.Div(it.ConversionFactor).Round(2)
				stockInputs = append(stockInputs, procurement.StockReceiptLineInput{
					ItemID:        it.ItemID,
					BatchNumber:   *it.BatchNumber,
					ExpiredDate:   *it.ExpiredDate,
					Quantity:      it.BaseQty,
					HNA:           hnaBase,
					PurchasePrice: it.BaseHPP,
					Notes:         fmt.Sprintf("GRN %s", grn.GRNNumber),
				})
				stockItemIdx = append(stockItemIdx, i)
			}

			invAmt := it.InventoryValue(grn.IsTaxCapitalized).Round(2)
			if invAmt.IsPositive() {
				coaCode := resolveDebitCOAForReceipt(catItem)
				if coaCode == "" {
					return fmt.Errorf("%w: item %s belum memiliki pemetaan COA persediaan/aset", ErrProductLineCOAMissing, catItem.Code)
				}
				debitByCOA[coaCode] = debitByCOA[coaCode].Add(invAmt)
			}
			if !grn.IsTaxCapitalized && it.TaxAmount.IsPositive() {
				if catItem.ProductLineCOA == nil || trimPtr(catItem.ProductLineCOA.PurchaseTaxCOACode) == nil {
					return fmt.Errorf("%w: item %s belum memiliki purchase_tax_coa_code untuk PPN Masukan", ErrProductLineCOAMissing, catItem.Code)
				}
				taxCOA := *catItem.ProductLineCOA.PurchaseTaxCOACode
				debitByCOA[taxCOA] = debitByCOA[taxCOA].Add(it.TaxAmount.Round(2))
			}
		}

		if len(stockInputs) > 0 {
			if grn.StorageID == nil {
				return ErrGRNStorageRequired
			}
			if s.storageReader != nil {
				st, err := s.storageReader.GetStorageInfo(txCtx, *grn.StorageID)
				if err != nil {
					return err
				}
				if !st.IsActive || st.Type == enums.StorageTypeVirtual {
					return procurement.ErrStorageNotReceivable
				}
			}
			invOut, err := s.inventoryPort.ReceivePurchase(txCtx, procurement.StockReceiptInput{
				StorageID:       *grn.StorageID,
				ReferenceID:     grn.ID,
				ReferenceNumber: grn.GRNNumber,
				IdempotencyKey:  "grn:" + cleanKey,
				Actor:           op,
				Items:           stockInputs,
			})
			if err != nil {
				return err
			}
			if len(invOut.Lines) != len(stockItemIdx) {
				return errors.New("jumlah baris output penerimaan inventory tidak sesuai dengan item stok")
			}
			for j, lineOut := range invOut.Lines {
				idx := stockItemIdx[j]
				bID := lineOut.StockBatchID
				mID := lineOut.StockMovementID
				grn.Items[idx].StockBatchID = &bID
				grn.Items[idx].StockMovementID = &mID
			}
		}

		// 3. Post jurnal GR-IR otomatis ke modul accounting
		if len(debitByCOA) > 0 {
			jRes, err := s.postBalancedJournal(txCtx, grn.ReceivedDate,
				fmt.Sprintf("Penerimaan Barang %s (SJ: %s)", grn.GRNNumber, grn.DeliveryNoteNumber),
				grn.GRNNumber, "grn:"+cleanKey, "GOODS_RECEIPT:"+grn.ID,
				debitByCOA, map[string]decimal.Decimal{grn.GRIRCOACode: sumAmounts(debitByCOA)}, op)
			if err != nil {
				return err
			}
			grn.JournalEntryID = &jRes.JournalEntryID
		}

		now := time.Now().UTC()
		grn.Status = DocStatusPosted
		grn.IdempotencyKey = &cleanKey
		grn.PostedAt = &now
		grn.PostedBy = &op
		grn.UpdatedAt = now
		grn.UpdatedBy = op

		if err := s.repo.UpdateGRNPosted(txCtx, grn); err != nil {
			if procurement.IsUniqueViolation(err) {
				return procurement.ErrDuplicateIdempotencyKey
			}
			return err
		}
		posted = grn
		return s.writeAudit(txCtx, op, "GRN_POST", "GOODS_RECEIPT", grn.ID, before, ToGRNResponse(grn))
	}); err != nil {
		return nil, err
	}

	res := ToGRNResponse(posted)
	return &res, nil
}

func (s *service) CancelGRN(ctx context.Context, id string, reason string, actor string) (*GRNResponse, error) {
	op := normalizeActor(actor)
	var updated *GoodsReceipt
	if err := s.runInTx(ctx, func(txCtx context.Context) error {
		grn, err := s.repo.FindGRNByIDForUpdate(txCtx, id)
		if err != nil {
			return err
		}
		if grn.Status != DocStatusDraft {
			return ErrGRNInvalidTransition
		}
		before := ToGRNResponse(grn)
		now := time.Now().UTC()
		grn.Status = DocStatusCancelled
		grn.CancelledAt = &now
		grn.CancelledBy = &op
		if r := strings.TrimSpace(reason); r != "" {
			grn.CancelReason = &r
		}
		grn.UpdatedAt = now
		grn.UpdatedBy = op
		if err := s.repo.UpdateGRNStatus(txCtx, grn); err != nil {
			return err
		}
		updated = grn
		return s.writeAudit(txCtx, op, "GRN_CANCEL", "GOODS_RECEIPT", grn.ID, before, ToGRNResponse(grn))
	}); err != nil {
		return nil, err
	}
	res := ToGRNResponse(updated)
	return &res, nil
}

func (s *service) CreateReturnDraft(ctx context.Context, req CreateReturnRequest, actor string) (*ReturnResponse, error) {
	if len(req.Items) == 0 {
		return nil, ErrReturnEmptyItems
	}
	cleanReason := strings.TrimSpace(req.Reason)
	if cleanReason == "" {
		return nil, ErrReturnReasonRequired
	}
	retDate, err := parseDate(req.ReturnDate)
	if err != nil {
		return nil, err
	}

	if s.supplierReader != nil {
		sup, err := s.supplierReader.GetSupplierInfo(ctx, strings.TrimSpace(req.SupplierID))
		if err != nil {
			return nil, err
		}
		if !sup.IsActive {
			return nil, purchaseorder.ErrPOSupplierInactive
		}
	}
	if s.storageReader != nil {
		st, err := s.storageReader.GetStorageInfo(ctx, strings.TrimSpace(req.StorageID))
		if err != nil {
			return nil, err
		}
		if !st.IsActive || st.Type == enums.StorageTypeVirtual {
			return nil, procurement.ErrStorageNotReceivable
		}
	}

	creditCOA := strings.TrimSpace(req.CreditCOACode)
	if creditCOA == "" {
		creditCOA = defaultGRIRCOACode
	}
	if err := s.resolveLiabilityCOA(ctx, creditCOA); err != nil {
		return nil, err
	}

	cleanSupplierID := strings.TrimSpace(req.SupplierID)
	headerGRNID := trimPtr(req.GoodsReceiptID)
	if headerGRNID != nil {
		refGRN, err := s.repo.FindGRNByID(ctx, *headerGRNID)
		if err != nil || refGRN.Status != DocStatusPosted || refGRN.SupplierID != cleanSupplierID {
			return nil, ErrReturnGRNInvalid
		}
	}

	items := make([]PurchaseReturnItem, 0, len(req.Items))
	itemCache := make(map[string]*procurement.CatalogItemInfo, len(req.Items))
	returnedByGRNItem := make(map[string]decimal.Decimal)
	for _, ri := range req.Items {
		if !ri.ReturnQty.IsPositive() {
			return nil, ErrInvalidQuantity
		}
		expDate, err := parseDate(ri.ExpiredDate)
		if err != nil {
			return nil, err
		}
		itemID := strings.TrimSpace(ri.ItemID)
		catItem, cached := itemCache[itemID]
		if !cached {
			catItem, err = s.catalogReader.GetPurchasableItem(ctx, itemID)
			if err != nil {
				return nil, err
			}
			itemCache[itemID] = catItem
		}
		if catItem.ItemType != enums.ItemTypeMedication && catItem.ItemType != enums.ItemTypeGeneral {
			return nil, ErrReturnAssetUnsupported
		}

		grnItemPtr := trimPtr(ri.GRNItemID)
		if grnItemPtr != nil {
			grnItem, err := s.repo.FindGRNItemByID(ctx, *grnItemPtr)
			if err != nil {
				return nil, ErrReturnGRNInvalid
			}
			parentGRN, err := s.repo.FindGRNByID(ctx, grnItem.GoodsReceiptID)
			if err != nil || parentGRN.Status != DocStatusPosted || parentGRN.SupplierID != cleanSupplierID {
				return nil, ErrReturnGRNInvalid
			}
			if headerGRNID != nil && parentGRN.ID != *headerGRNID {
				return nil, ErrReturnGRNInvalid
			}
			if grnItem.ItemID != catItem.ItemID {
				return nil, ErrReturnGRNInvalid
			}
			returnedByGRNItem[grnItem.ID] = returnedByGRNItem[grnItem.ID].Add(ri.ReturnQty)
			maxReturnable := grnItem.ReceivedQty.Sub(grnItem.InvoicedQty)
			if returnedByGRNItem[grnItem.ID].GreaterThan(maxReturnable) {
				return nil, ErrReturnGRNInvalid
			}
		}

		unit, err := resolveUnit(catItem.Units, strings.TrimSpace(ri.UnitID))
		if err != nil {
			return nil, err
		}

		items = append(items, PurchaseReturnItem{
			GRNItemID:        grnItemPtr,
			ItemID:           catItem.ItemID,
			UnitID:           unit.UnitID,
			UnitName:         unit.UnitName,
			ConversionFactor: unit.ConversionFactor,
			ReturnQty:        ri.ReturnQty,
			BaseQty:          ri.ReturnQty.Mul(unit.ConversionFactor),
			BatchNumber:      strings.TrimSpace(ri.BatchNumber),
			ExpiredDate:      expDate,
		})
	}

	op := normalizeActor(actor)
	now := time.Now().UTC()
	var ret *PurchaseReturn

	if err := s.runInTx(ctx, func(txCtx context.Context) error {
		retNum, err := s.repo.NextReturnNumber(txCtx, retDate)
		if err != nil {
			return err
		}
		ret = &PurchaseReturn{
			ReturnNumber:   retNum,
			SupplierID:     strings.TrimSpace(req.SupplierID),
			GoodsReceiptID: trimPtr(req.GoodsReceiptID),
			StorageID:      strings.TrimSpace(req.StorageID),
			ReturnDate:     retDate,
			Reason:         cleanReason,
			CreditCOACode:  creditCOA,
			TotalAmount:    decimal.Zero,
			Status:         DocStatusDraft,
			CreatedAt:      now,
			CreatedBy:      op,
			UpdatedAt:      now,
			UpdatedBy:      op,
			Items:          items,
		}
		if err := s.repo.CreateReturn(txCtx, ret); err != nil {
			return err
		}
		return s.writeAudit(txCtx, op, "PURCHASE_RETURN_CREATE", "PURCHASE_RETURN", ret.ID, nil, ToReturnResponse(ret))
	}); err != nil {
		return nil, err
	}

	res := ToReturnResponse(ret)
	return &res, nil
}

func (s *service) GetReturnByID(ctx context.Context, id string) (*ReturnResponse, error) {
	ret, err := s.repo.FindReturnByID(ctx, id)
	if err != nil {
		return nil, err
	}
	res := ToReturnResponse(ret)
	return &res, nil
}

func (s *service) ListReturns(ctx context.Context, params ListParams) ([]ReturnResponse, int64, error) {
	rows, total, err := s.repo.ListReturns(ctx, params)
	if err != nil {
		return nil, 0, err
	}
	res := make([]ReturnResponse, len(rows))
	for i := range rows {
		res[i] = ToReturnResponse(&rows[i])
	}
	return res, total, nil
}

func (s *service) PostReturn(ctx context.Context, id string, idempotencyKey string, actor string) (*ReturnResponse, error) {
	cleanKey := strings.TrimSpace(idempotencyKey)
	if cleanKey == "" {
		return nil, ErrIdempotencyRequired
	}
	op := normalizeActor(actor)
	var posted *PurchaseReturn

	if err := s.runInTx(ctx, func(txCtx context.Context) error {
		if existing, err := s.repo.FindReturnByIdempotencyKey(txCtx, cleanKey); err == nil && existing != nil {
			if existing.ID == id {
				posted = existing
				return nil
			}
			return procurement.ErrDuplicateIdempotencyKey
		} else if err != nil && !errors.Is(err, ErrReturnNotFound) {
			return err
		}

		ret, err := s.repo.FindReturnByIDForUpdate(txCtx, id)
		if err != nil {
			return err
		}
		if ret.Status == DocStatusPosted {
			if ret.IdempotencyKey != nil && *ret.IdempotencyKey == cleanKey {
				posted = ret
				return nil
			}
			return ErrReturnInvalidTransition
		}
		if ret.Status != DocStatusDraft {
			return ErrReturnInvalidTransition
		}
		before := ToReturnResponse(ret)

		stockInputs := make([]procurement.StockReturnLineInput, len(ret.Items))
		for i, it := range ret.Items {
			stockInputs[i] = procurement.StockReturnLineInput{
				ItemID:      it.ItemID,
				BatchNumber: it.BatchNumber,
				ExpiredDate: it.ExpiredDate,
				Quantity:    it.BaseQty,
				Notes:       fmt.Sprintf("Retur %s: %s", ret.ReturnNumber, ret.Reason),
			}
		}

		invOut, err := s.inventoryPort.ReturnPurchase(txCtx, procurement.StockReturnInput{
			StorageID:       ret.StorageID,
			ReferenceID:     ret.ID,
			ReferenceNumber: ret.ReturnNumber,
			IdempotencyKey:  "ret:" + cleanKey,
			Reason:          ret.Reason,
			Actor:           op,
			Items:           stockInputs,
		})
		if err != nil {
			return err
		}
		if len(invOut.Lines) != len(ret.Items) {
			return errors.New("jumlah baris output retur inventory tidak sesuai dengan item retur")
		}

		poReturnMap := make(map[string]decimal.Decimal)
		creditByCOA := make(map[string]decimal.Decimal)
		totalAmount := decimal.Zero
		for i, lineOut := range invOut.Lines {
			ret.Items[i].UnitHPPSnapshot = lineOut.UnitPurchasePrice
			lineTotal := lineOut.QuantityDeducted.Mul(lineOut.UnitPurchasePrice).Round(2)
			ret.Items[i].LineTotal = lineTotal
			bID := lineOut.StockBatchID
			mID := lineOut.StockMovementID
			ret.Items[i].StockBatchID = &bID
			ret.Items[i].StockMovementID = &mID
			totalAmount = totalAmount.Add(lineTotal)

			if ret.Items[i].GRNItemID != nil && strings.TrimSpace(*ret.Items[i].GRNItemID) != "" {
				grnItem, err := s.repo.FindGRNItemByID(txCtx, strings.TrimSpace(*ret.Items[i].GRNItemID))
				if err != nil {
					return err
				}
				poReturnMap[grnItem.POItemID] = poReturnMap[grnItem.POItemID].Add(ret.Items[i].ReturnQty)
			}

			catItem, err := s.catalogReader.GetPurchasableItem(txCtx, ret.Items[i].ItemID)
			if err != nil {
				return err
			}
			invCOA := resolveDebitCOAForReceipt(catItem)
			if invCOA == "" {
				return fmt.Errorf("%w: item %s belum memiliki COA persediaan", ErrProductLineCOAMissing, catItem.Code)
			}
			if lineTotal.IsPositive() {
				creditByCOA[invCOA] = creditByCOA[invCOA].Add(lineTotal)
			}
		}

		if len(poReturnMap) > 0 && s.poPort != nil {
			poReturnKeys := sortedKeys(poReturnMap)
			poReturnLines := make([]purchaseorder.ReturnLineAllocation, 0, len(poReturnKeys))
			for _, poItemID := range poReturnKeys {
				poReturnLines = append(poReturnLines, purchaseorder.ReturnLineAllocation{
					POItemID:    poItemID,
					ReturnedQty: poReturnMap[poItemID],
				})
			}
			if err := s.poPort.ApplyReturnQuantities(txCtx, poReturnLines, op); err != nil {
				return err
			}
		}

		if totalAmount.IsPositive() {
			jRes, err := s.postBalancedJournal(txCtx, ret.ReturnDate,
				fmt.Sprintf("Retur Pembelian %s (%s)", ret.ReturnNumber, ret.Reason),
				ret.ReturnNumber, "ret:"+cleanKey, "PURCHASE_RETURN:"+ret.ID,
				map[string]decimal.Decimal{ret.CreditCOACode: totalAmount}, creditByCOA, op)
			if err != nil {
				return err
			}
			ret.JournalEntryID = &jRes.JournalEntryID
		}

		now := time.Now().UTC()
		ret.TotalAmount = totalAmount
		ret.Status = DocStatusPosted
		ret.IdempotencyKey = &cleanKey
		ret.PostedAt = &now
		ret.PostedBy = &op
		ret.UpdatedAt = now
		ret.UpdatedBy = op

		if err := s.repo.UpdateReturnPosted(txCtx, ret); err != nil {
			if procurement.IsUniqueViolation(err) {
				return procurement.ErrDuplicateIdempotencyKey
			}
			return err
		}
		posted = ret
		return s.writeAudit(txCtx, op, "PURCHASE_RETURN_POST", "PURCHASE_RETURN", ret.ID, before, ToReturnResponse(ret))
	}); err != nil {
		return nil, err
	}

	res := ToReturnResponse(posted)
	return &res, nil
}

func (s *service) CancelReturn(ctx context.Context, id string, reason string, actor string) (*ReturnResponse, error) {
	op := normalizeActor(actor)
	var updated *PurchaseReturn
	if err := s.runInTx(ctx, func(txCtx context.Context) error {
		ret, err := s.repo.FindReturnByIDForUpdate(txCtx, id)
		if err != nil {
			return err
		}
		if ret.Status != DocStatusDraft {
			return ErrReturnInvalidTransition
		}
		before := ToReturnResponse(ret)
		now := time.Now().UTC()
		ret.Status = DocStatusCancelled
		ret.CancelledAt = &now
		ret.CancelledBy = &op
		if r := strings.TrimSpace(reason); r != "" {
			ret.CancelReason = &r
		}
		ret.UpdatedAt = now
		ret.UpdatedBy = op
		if err := s.repo.UpdateReturnStatus(txCtx, ret); err != nil {
			return err
		}
		updated = ret
		return s.writeAudit(txCtx, op, "PURCHASE_RETURN_CANCEL", "PURCHASE_RETURN", ret.ID, before, ToReturnResponse(ret))
	}); err != nil {
		return nil, err
	}
	res := ToReturnResponse(updated)
	return &res, nil
}

// GetGRNItemForMatch mengembalikan snapshot baris GRN untuk proses 3-way matching di modul invoice.
func (s *service) GetGRNItemForMatch(ctx context.Context, grnItemID string) (*GRNItemForMatch, error) {
	item, err := s.repo.FindGRNItemByID(ctx, grnItemID)
	if err != nil {
		return nil, err
	}
	grn, err := s.repo.FindGRNByID(ctx, item.GoodsReceiptID)
	if err != nil {
		return nil, err
	}
	return &GRNItemForMatch{
		GRNItemID:        item.ID,
		GRNID:            grn.ID,
		GRNNumber:        grn.GRNNumber,
		GRNStatus:        grn.Status,
		SupplierID:       grn.SupplierID,
		POItemID:         item.POItemID,
		ItemID:           item.ItemID,
		ReceivedQty:      item.ReceivedQty,
		InvoicedQty:      item.InvoicedQty,
		RemainingQty:     item.ReceivedQty.Sub(item.InvoicedQty),
		UnitPrice:        item.UnitPrice,
		DiscountAmount:   item.DiscountAmount,
		TaxAmount:        item.TaxAmount,
		LineTotal:        item.LineTotal,
		IsTaxCapitalized: grn.IsTaxCapitalized,
		GRIRCOACode:      grn.GRIRCOACode,
	}, nil
}

// ConsumeGRNItemInvoicedQty mengunci baris GRN dan mencatat kuantitas yang telah difakturkan secara atomik.
func (s *service) ConsumeGRNItemInvoicedQty(ctx context.Context, items []InvoiceMatchAllocation) error {
	return s.adjustGRNInvoicedQty(ctx, items, true)
}

// ReleaseGRNItemInvoicedQty melepaskan kuantitas GRN saat faktur PBF dibatalkan (void) sebelum pelunasan.
func (s *service) ReleaseGRNItemInvoicedQty(ctx context.Context, items []InvoiceMatchAllocation) error {
	return s.adjustGRNInvoicedQty(ctx, items, false)
}

func (s *service) adjustGRNInvoicedQty(ctx context.Context, items []InvoiceMatchAllocation, consume bool) error {
	if len(items) == 0 {
		return nil
	}
	sorted := append([]InvoiceMatchAllocation(nil), items...)
	sort.Slice(sorted, func(i, j int) bool {
		return sorted[i].GRNItemID < sorted[j].GRNItemID
	})
	return s.runInTx(ctx, func(txCtx context.Context) error {
		touchedGRNs := make(map[string]struct{})
		for _, alloc := range sorted {
			if !alloc.Quantity.IsPositive() {
				continue
			}
			grnItem, err := s.repo.FindGRNItemByIDForUpdate(txCtx, alloc.GRNItemID)
			if err != nil {
				return err
			}
			grn, err := s.repo.FindGRNByID(txCtx, grnItem.GoodsReceiptID)
			if err != nil {
				return err
			}
			if grn.Status != DocStatusPosted {
				return ErrGRNNotPostedForInvoice
			}
			if consume {
				if grnItem.InvoicedQty.Add(alloc.Quantity).GreaterThan(grnItem.ReceivedQty) {
					return ErrOverInvoiceGRN
				}
				grnItem.InvoicedQty = grnItem.InvoicedQty.Add(alloc.Quantity)
			} else {
				next := grnItem.InvoicedQty.Sub(alloc.Quantity)
				if next.IsNegative() {
					next = decimal.Zero
				}
				grnItem.InvoicedQty = next
			}
			if err := s.repo.UpdateGRNItemInvoicedQty(txCtx, grnItem); err != nil {
				return err
			}
			touchedGRNs[grn.ID] = struct{}{}
		}

		action := "GRN_INVOICED_CONSUME"
		if !consume {
			action = "GRN_INVOICED_RELEASE"
		}
		grnIDs := make([]string, 0, len(touchedGRNs))
		for grnID := range touchedGRNs {
			grnIDs = append(grnIDs, grnID)
		}
		sort.Strings(grnIDs)
		for _, grnID := range grnIDs {
			if err := s.writeAudit(txCtx, "SYSTEM", action, "GOODS_RECEIPT", grnID, nil, sorted); err != nil {
				return err
			}
		}
		return nil
	})
}

func (s *service) postBalancedJournal(
	ctx context.Context,
	entryDate time.Time,
	description string,
	refNumber string,
	idempotencyKey string,
	sourceID string,
	debitByCOA map[string]decimal.Decimal,
	creditByCOA map[string]decimal.Decimal,
	actor string,
) (*procurement.ProcurementJournalOutput, error) {
	if s.journalPort == nil || s.accountVerifier == nil {
		return nil, errors.New("accounting port dan account verifier wajib tersedia saat posting")
	}

	lines := make([]procurement.ProcurementJournalLine, 0, len(debitByCOA)+len(creditByCOA))

	debitCodes := sortedKeys(debitByCOA)
	for _, code := range debitCodes {
		amt := debitByCOA[code].Round(2)
		if !amt.IsPositive() {
			continue
		}
		acc, err := s.accountVerifier.ResolvePostableAccountByCode(ctx, code)
		if err != nil {
			return nil, err
		}
		memo := description
		lines = append(lines, procurement.ProcurementJournalLine{
			AccountID:     acc.ID,
			EntryPosition: procurement.JournalEntryPositionDebit,
			Amount:        amt,
			Memo:          &memo,
		})
	}

	creditCodes := sortedKeys(creditByCOA)
	for _, code := range creditCodes {
		amt := creditByCOA[code].Round(2)
		if !amt.IsPositive() {
			continue
		}
		acc, err := s.accountVerifier.ResolvePostableAccountByCode(ctx, code)
		if err != nil {
			return nil, err
		}
		memo := description
		lines = append(lines, procurement.ProcurementJournalLine{
			AccountID:     acc.ID,
			EntryPosition: procurement.JournalEntryPositionCredit,
			Amount:        amt,
			Memo:          &memo,
		})
	}

	refPtr := refNumber
	keyPtr := idempotencyKey
	return s.journalPort.PostProcurementJournal(ctx, procurement.ProcurementJournalInput{
		EntryDate:       entryDate,
		Description:     description,
		ReferenceNumber: &refPtr,
		IdempotencyKey:  &keyPtr,
		SourceModule:    "PROCUREMENT",
		SourceID:        sourceID,
		Lines:           lines,
		Actor:           actor,
	})
}

func resolveDebitCOAForReceipt(item *procurement.CatalogItemInfo) string {
	if item.ProductLineCOA == nil {
		return ""
	}
	if item.ItemType == enums.ItemTypeAsset {
		if item.ProductLineCOA.AssetCOACode != nil {
			return strings.TrimSpace(*item.ProductLineCOA.AssetCOACode)
		}
		return ""
	}
	if item.ProductLineCOA.InventoryCOACode != nil {
		return strings.TrimSpace(*item.ProductLineCOA.InventoryCOACode)
	}
	return ""
}

func sortedKeys(m map[string]decimal.Decimal) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

func sumAmounts(m map[string]decimal.Decimal) decimal.Decimal {
	total := decimal.Zero
	for _, v := range m {
		total = total.Add(v.Round(2))
	}
	return total
}

func resolveUnit(units []procurement.CatalogUnitInfo, unitID string) (procurement.CatalogUnitInfo, error) {
	if len(units) == 0 {
		return procurement.CatalogUnitInfo{}, procurement.ErrPurchaseUnitNotFound
	}
	if unitID != "" {
		for _, u := range units {
			if u.UnitID == unitID {
				if !u.ConversionFactor.IsPositive() {
					return procurement.CatalogUnitInfo{}, procurement.ErrInvalidConversionFactor
				}
				return u, nil
			}
		}
		return procurement.CatalogUnitInfo{}, procurement.ErrPurchaseUnitNotFound
	}
	for _, u := range units {
		if u.IsPurchaseUnit && u.ConversionFactor.IsPositive() {
			return u, nil
		}
	}
	for _, u := range units {
		if u.IsBaseUnit && u.ConversionFactor.IsPositive() {
			return u, nil
		}
	}
	return units[0], nil
}

func trimPtr(p *string) *string {
	if p == nil {
		return nil
	}
	trimmed := strings.TrimSpace(*p)
	if trimmed == "" {
		return nil
	}
	return &trimmed
}

func parseDate(s string) (time.Time, error) {
	t, err := time.Parse("2006-01-02", strings.TrimSpace(s))
	if err != nil {
		return time.Time{}, fmt.Errorf("%w: %v", ErrInvalidDateFormat, err)
	}
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC), nil
}

func parseOptionalDate(s *string) (*time.Time, error) {
	p := trimPtr(s)
	if p == nil {
		return nil, nil
	}
	t, err := parseDate(*p)
	if err != nil {
		return nil, err
	}
	return &t, nil
}

func normalizeActor(actor string) string {
	a := strings.TrimSpace(actor)
	if a == "" {
		return "SYSTEM"
	}
	return a
}

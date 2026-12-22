package account

import (
	"context"
	"errors"
	"strings"
	"time"

	"hosim-go/internal/audit"
	"hosim-go/internal/database"
	"hosim-go/pkg/enums"

	"gorm.io/gorm"
)

// Service mengorkestrasi logika bisnis dan validasi hierarki bagan akun
type Service interface {
	CreateAccount(ctx context.Context, req CreateAccountRequest, operator string) (*AccountResponse, error)
	UpdateAccount(ctx context.Context, id string, req UpdateAccountRequest, operator string) (*AccountResponse, error)
	DeleteAccount(ctx context.Context, id string, operator string) error
	GetByID(ctx context.Context, id string) (*AccountResponse, error)
	GetByCode(ctx context.Context, code string) (*AccountResponse, error)
	GetByCodes(ctx context.Context, codes []string) (map[string]*AccountResponse, error)
	List(ctx context.Context, params AccountListParams) ([]AccountResponse, int64, error)
	GetTree(ctx context.Context, activeOnly bool) ([]AccountTreeNode, error)
	ListPostable(ctx context.Context) ([]AccountResponse, error)
	ListTreasury(ctx context.Context) ([]AccountResponse, error)
}

// AccountServiceOption mengonfigurasi dependensi opsional untuk Account Service.
type AccountServiceOption func(*service)

// WithTransactionManager menyuntikkan TransactionManager untuk atomisitas mutasi & audit.
func WithTransactionManager(txManager database.TransactionManager) AccountServiceOption {
	return func(s *service) {
		s.txManager = txManager
	}
}

// WithAuditWriter menyuntikkan AuditWriter untuk pencatatan jejak audit append-only.
func WithAuditWriter(auditWriter audit.AuditWriter) AccountServiceOption {
	return func(s *service) {
		s.auditWriter = auditWriter
	}
}

type service struct {
	repo        Repository
	txManager   database.TransactionManager
	auditWriter audit.AuditWriter
}

func NewService(repo Repository, opts ...AccountServiceOption) Service {
	s := &service{repo: repo}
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

func (s *service) writeAudit(ctx context.Context, operator, action, resourceID string, before, after any) error {
	if s.auditWriter == nil {
		return nil
	}
	actor := audit.ResolveActor(ctx, operator)
	return s.auditWriter.Write(ctx, audit.AuditEntry{
		ActorID:       actor.ActorID,
		ActorUsername: actor.ActorUsername,
		ActorRole:     actor.ActorRole,
		Action:        action,
		ResourceType:  "CHART_OF_ACCOUNT",
		ResourceID:    resourceID,
		Before:        before,
		After:         after,
		CorrelationID: actor.CorrelationID,
		Timestamp:     time.Now().UTC(),
	})
}

func (s *service) CreateAccount(ctx context.Context, req CreateAccountRequest, operator string) (*AccountResponse, error) {
	req.Code = strings.TrimSpace(req.Code)
	req.Name = strings.TrimSpace(req.Name)

	if req.Code == "" {
		return nil, ErrAccountCodeRequired
	}
	if req.Name == "" {
		return nil, ErrAccountNameRequired
	}
	if !IsValidType(req.Type) {
		return nil, ErrInvalidAccountType
	}

	// 1. Cek keunikan kode akun
	existing, err := s.repo.FindByCode(ctx, req.Code)
	if err == nil && existing != nil {
		return nil, ErrAccountCodeAlreadyExists
	}
	if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, err
	}

	// 2. Evaluasi hierarki induk (Parent)
	var parent *ChartOfAccount
	accountLevel := 1
	var parentCode *string

	if req.ParentID != nil && strings.TrimSpace(*req.ParentID) != "" {
		pID := strings.TrimSpace(*req.ParentID)
		parent, err = s.repo.FindByID(ctx, pID)
		if err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return nil, ErrParentAccountNotFound
			}
			return nil, err
		}

		// Invariant: Tipe akun anak wajib sama dengan tipe akun induk
		if req.Type != parent.Type {
			return nil, ErrTypeMismatchWithParent
		}

		// Invariant: Induk tidak boleh berupa akun kas/bank treasury atau sudah pernah dijurnal
		if parent.IsTreasuryAccount {
			return nil, ErrCannotAddChildToTreasuryAccount
		}
		usedInJournal, err := s.repo.IsAccountUsedInJournal(ctx, parent.ID)
		if err != nil {
			return nil, err
		}
		if usedInJournal {
			return nil, ErrCannotAddChildToPostedAccount
		}

		accountLevel = parent.AccountLevel + 1
		pCode := parent.Code
		parentCode = &pCode
		req.ParentID = &pID
	} else {
		req.ParentID = nil
	}

	// 3. Tentukan posisi saldo normal (default atau override)
	position := DefaultPositionForType(req.Type)
	if req.Position != nil && *req.Position != "" {
		if !IsValidPosition(*req.Position) {
			return nil, ErrInvalidAccountPosition
		}
		position = *req.Position
	}

	// 4. Tentukan kategori laporan & aktivitas arus kas (eksplisit atau default standar)
	reportCat := enums.DefaultReportCategory(req.Type, req.Code, position)
	if req.ReportCategory != nil && *req.ReportCategory != "" {
		reportCat = *req.ReportCategory
	}
	cfActivity := enums.DefaultCashFlowActivity(req.Type, reportCat)
	if req.CashFlowActivity != nil && *req.CashFlowActivity != "" {
		cfActivity = *req.CashFlowActivity
	}

	// 5. Invariant Akun Perbendaharaan (Treasury)
	if req.IsTreasuryAccount {
		if req.Type != AccountTypeAsset {
			return nil, ErrTreasuryMustBeAsset
		}
	}

	currency := "IDR"
	if strings.TrimSpace(req.Currency) != "" {
		currency = strings.ToUpper(strings.TrimSpace(req.Currency))
	}

	isActive := true
	if req.IsActive != nil {
		isActive = *req.IsActive
	}

	isPostable := true
	if req.IsPostable != nil {
		isPostable = *req.IsPostable
	}

	acc := &ChartOfAccount{
		ParentID:          req.ParentID,
		ParentCode:        parentCode,
		Code:              req.Code,
		Name:              req.Name,
		Description:       req.Description,
		Type:              req.Type,
		Position:          position,
		ReportCategory:    reportCat,
		CashFlowActivity:  cfActivity,
		AccountLevel:      accountLevel,
		IsPostable:        isPostable,
		IsTreasuryAccount: req.IsTreasuryAccount,
		IsControlAccount:  req.IsControlAccount,
		BankName:          req.BankName,
		BankAccountNumber: req.BankAccountNumber,
		Currency:          currency,
		IsActive:          isActive,
		CreatedBy:         operator,
		UpdatedBy:         operator,
	}

	if err := acc.Validate(); err != nil {
		return nil, err
	}

	// 6. Simpan, perbarui status induk bila ada induk, dan catat audit trail secara atomik
	err = s.runInTx(ctx, func(txCtx context.Context) error {
		if parent != nil {
			if err := s.repo.CreateWithParentUpdate(txCtx, acc, parent.ID); err != nil {
				return err
			}
		} else {
			if err := s.repo.Create(txCtx, acc); err != nil {
				return err
			}
		}
		return s.writeAudit(txCtx, operator, "ACCOUNT_CREATE", acc.ID, nil, toAccountResponse(acc))
	})
	if err != nil {
		return nil, err
	}

	return toAccountResponse(acc), nil
}

func (s *service) UpdateAccount(ctx context.Context, id string, req UpdateAccountRequest, operator string) (*AccountResponse, error) {
	acc, err := s.repo.FindByID(ctx, id)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrAccountNotFound
		}
		return nil, err
	}

	beforeSnapshot := toAccountResponse(acc)

	req.Name = strings.TrimSpace(req.Name)
	if req.Name == "" {
		return nil, ErrAccountNameRequired
	}

	positionChanged := false
	if req.Position != nil && *req.Position != "" {
		if !IsValidPosition(*req.Position) {
			return nil, ErrInvalidAccountPosition
		}
		if *req.Position != acc.Position {
			positionChanged = true
			acc.Position = *req.Position
		}
	}

	currencyChanged := false
	if strings.TrimSpace(req.Currency) != "" {
		newCur := strings.ToUpper(strings.TrimSpace(req.Currency))
		if newCur != acc.Currency {
			currencyChanged = true
		}
		acc.Currency = newCur
	}

	if positionChanged || currencyChanged {
		usedInJournal, err := s.repo.IsAccountUsedInJournal(ctx, acc.ID)
		if err != nil {
			return nil, err
		}
		if usedInJournal {
			return nil, ErrCannotModifyPostedAccountAttributes
		}
	}

	if req.ReportCategory != nil && *req.ReportCategory != "" {
		acc.ReportCategory = *req.ReportCategory
	} else if acc.ReportCategory == "" {
		acc.ReportCategory = enums.DefaultReportCategory(acc.Type, acc.Code, acc.Position)
	}

	if req.CashFlowActivity != nil && *req.CashFlowActivity != "" {
		acc.CashFlowActivity = *req.CashFlowActivity
	} else if acc.CashFlowActivity == "" {
		acc.CashFlowActivity = enums.DefaultCashFlowActivity(acc.Type, acc.ReportCategory)
	}

	// Invariant Akun Perbendaharaan
	if req.IsTreasuryAccount {
		if acc.Type != AccountTypeAsset {
			return nil, ErrTreasuryMustBeAsset
		}
		if !acc.IsPostable {
			return nil, ErrTreasuryMustBePostable
		}
	}

	acc.Name = req.Name
	acc.Description = req.Description
	acc.IsTreasuryAccount = req.IsTreasuryAccount
	if req.IsControlAccount != nil {
		acc.IsControlAccount = *req.IsControlAccount
	}
	acc.BankName = req.BankName
	acc.BankAccountNumber = req.BankAccountNumber
	if req.IsActive != nil {
		acc.IsActive = *req.IsActive
	}
	acc.UpdatedBy = operator

	if err := acc.Validate(); err != nil {
		return nil, err
	}

	err = s.runInTx(ctx, func(txCtx context.Context) error {
		if err := s.repo.Update(txCtx, acc); err != nil {
			return err
		}
		return s.writeAudit(txCtx, operator, "ACCOUNT_UPDATE", acc.ID, beforeSnapshot, toAccountResponse(acc))
	})
	if err != nil {
		return nil, err
	}

	return toAccountResponse(acc), nil
}

func (s *service) DeleteAccount(ctx context.Context, id string, operator string) error {
	acc, err := s.repo.FindByID(ctx, id)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return ErrAccountNotFound
		}
		return err
	}

	// 0. Akun Level 1 (klasifikasi pokok/root: Aset, Kewajiban, Ekuitas, Pendapatan, Beban) dilindungi secara permanen
	if acc.AccountLevel <= 1 {
		return ErrCannotDeleteLevelOneAccount
	}

	// 1. Cek apakah akun memiliki anak aktif
	childrenCount, err := s.repo.FindChildrenCount(ctx, id)
	if err != nil {
		return err
	}
	if childrenCount > 0 {
		return ErrCannotDeleteAccountWithChildren
	}

	// 2. Cek apakah akun sudah digunakan dalam transaksi jurnal
	usedInJournal, err := s.repo.IsAccountUsedInJournal(ctx, id)
	if err != nil {
		return err
	}
	if usedInJournal {
		return ErrCannotDeleteAccountInUse
	}

	// 3. Cek apakah akun digunakan dalam tarif tindakan atau buku tarif
	inUse, err := s.repo.IsCodeUsedInTariff(ctx, acc.Code)
	if err != nil {
		return err
	}
	if inUse {
		return ErrCannotDeleteAccountInUse
	}

	beforeSnapshot := toAccountResponse(acc)

	// 4. Lakukan soft delete, periksa pemulihan induk, dan tulis audit log secara atomik
	return s.runInTx(ctx, func(txCtx context.Context) error {
		if err := s.repo.DeleteWithParentCheck(txCtx, id, acc.ParentID, operator); err != nil {
			return err
		}
		return s.writeAudit(txCtx, operator, "ACCOUNT_DELETE", acc.ID, beforeSnapshot, nil)
	})
}

func (s *service) GetByID(ctx context.Context, id string) (*AccountResponse, error) {
	acc, err := s.repo.FindByID(ctx, id)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrAccountNotFound
		}
		return nil, err
	}
	return toAccountResponse(acc), nil
}

func (s *service) GetByCode(ctx context.Context, code string) (*AccountResponse, error) {
	acc, err := s.repo.FindByCode(ctx, code)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrAccountNotFound
		}
		return nil, err
	}
	return toAccountResponse(acc), nil
}

func (s *service) GetByCodes(ctx context.Context, codes []string) (map[string]*AccountResponse, error) {
	seen := make(map[string]struct{}, len(codes))
	unique := make([]string, 0, len(codes))
	for _, raw := range codes {
		trimmed := strings.TrimSpace(raw)
		if trimmed == "" {
			continue
		}
		if _, ok := seen[trimmed]; ok {
			continue
		}
		seen[trimmed] = struct{}{}
		unique = append(unique, trimmed)
	}
	out := make(map[string]*AccountResponse, len(unique))
	if len(unique) == 0 {
		return out, nil
	}
	rows, err := s.repo.FindByCodes(ctx, unique)
	if err != nil {
		return nil, err
	}
	for i := range rows {
		resp := toAccountResponse(&rows[i])
		out[resp.Code] = resp
	}
	return out, nil
}

func (s *service) List(ctx context.Context, params AccountListParams) ([]AccountResponse, int64, error) {
	accounts, total, err := s.repo.FindAll(ctx, params)
	if err != nil {
		return nil, 0, err
	}

	responses := make([]AccountResponse, len(accounts))
	for i := range accounts {
		responses[i] = *toAccountResponse(&accounts[i])
	}

	return responses, total, nil
}

func (s *service) GetTree(ctx context.Context, activeOnly bool) ([]AccountTreeNode, error) {
	accounts, err := s.repo.FindAllRaw(ctx, activeOnly)
	if err != nil {
		return nil, err
	}

	return buildTree(accounts), nil
}

func (s *service) ListPostable(ctx context.Context) ([]AccountResponse, error) {
	isPostable := true
	isActive := true
	params := AccountListParams{
		Limit:      500,
		IsPostable: &isPostable,
		IsActive:   &isActive,
	}

	accounts, _, err := s.repo.FindAll(ctx, params)
	if err != nil {
		return nil, err
	}

	responses := make([]AccountResponse, len(accounts))
	for i := range accounts {
		responses[i] = *toAccountResponse(&accounts[i])
	}
	return responses, nil
}

func (s *service) ListTreasury(ctx context.Context) ([]AccountResponse, error) {
	isTreasury := true
	isActive := true
	params := AccountListParams{
		Limit:      500,
		IsTreasury: &isTreasury,
		IsActive:   &isActive,
	}

	accounts, _, err := s.repo.FindAll(ctx, params)
	if err != nil {
		return nil, err
	}

	responses := make([]AccountResponse, len(accounts))
	for i := range accounts {
		responses[i] = *toAccountResponse(&accounts[i])
	}
	return responses, nil
}

// -------------------------------------------------------------
// Helper Functions: Tree Builder & DTO Mapper
// -------------------------------------------------------------

func buildTree(accounts []ChartOfAccount) []AccountTreeNode {
	childrenMap := make(map[string][]ChartOfAccount)
	var rootAccounts []ChartOfAccount

	for _, a := range accounts {
		if a.ParentID == nil || *a.ParentID == "" {
			rootAccounts = append(rootAccounts, a)
		} else {
			childrenMap[*a.ParentID] = append(childrenMap[*a.ParentID], a)
		}
	}

	var convert func(a ChartOfAccount) AccountTreeNode
	convert = func(a ChartOfAccount) AccountTreeNode {
		childAccounts := childrenMap[a.ID]
		children := make([]AccountTreeNode, len(childAccounts))
		for i, ca := range childAccounts {
			children[i] = convert(ca)
		}

		return AccountTreeNode{
			ID:                a.ID,
			Code:              a.Code,
			ParentID:          a.ParentID,
			ParentCode:        a.ParentCode,
			Name:              a.Name,
			Description:       a.Description,
			Type:              a.Type,
			Position:          a.Position,
			ReportCategory:    a.ReportCategory,
			CashFlowActivity:  a.CashFlowActivity,
			AccountLevel:      a.AccountLevel,
			IsPostable:        a.IsPostable,
			IsTreasuryAccount: a.IsTreasuryAccount,
			IsControlAccount:  a.IsControlAccount,
			BankName:          a.BankName,
			BankAccountNumber: a.BankAccountNumber,
			Currency:          a.Currency,
			IsActive:          a.IsActive,
			Children:          children,
		}
	}

	result := make([]AccountTreeNode, len(rootAccounts))
	for i, ra := range rootAccounts {
		result[i] = convert(ra)
	}
	return result
}

func toAccountResponse(a *ChartOfAccount) *AccountResponse {
	return &AccountResponse{
		ID:                a.ID,
		Code:              a.Code,
		ParentID:          a.ParentID,
		ParentCode:        a.ParentCode,
		Name:              a.Name,
		Description:       a.Description,
		Type:              a.Type,
		Position:          a.Position,
		ReportCategory:    a.ReportCategory,
		CashFlowActivity:  a.CashFlowActivity,
		AccountLevel:      a.AccountLevel,
		IsPostable:        a.IsPostable,
		IsTreasuryAccount: a.IsTreasuryAccount,
		IsControlAccount:  a.IsControlAccount,
		BankName:          a.BankName,
		BankAccountNumber: a.BankAccountNumber,
		Currency:          a.Currency,
		IsActive:          a.IsActive,
		CreatedAt:         a.CreatedAt,
		UpdatedAt:         a.UpdatedAt,
	}
}

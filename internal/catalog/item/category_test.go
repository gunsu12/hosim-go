package item_test

import (
	"context"
	"errors"
	"testing"

	"hosim-go/internal/catalog/item"
	"hosim-go/pkg/enums"
)

type mockCategoryProductLineRepo struct {
	item.Repository
	findCategoryByCodeFn func(ctx context.Context, code string) (*item.ItemCategory, error)
	createCategoryFn     func(ctx context.Context, cat *item.ItemCategory) error
	findCategoryByIDFn   func(ctx context.Context, id string) (*item.ItemCategory, error)
	updateCategoryFn     func(ctx context.Context, cat *item.ItemCategory) error
	deleteCategoryFn     func(ctx context.Context, id string, deletedBy string) error
	findAllCategoriesFn  func(ctx context.Context, params item.CategoryListParams) ([]item.ItemCategory, int64, error)

	findProductLineByCodeFn func(ctx context.Context, code string) (*item.ItemProductLine, error)
	createProductLineFn     func(ctx context.Context, pl *item.ItemProductLine) error
	findProductLineByIDFn   func(ctx context.Context, id string) (*item.ItemProductLine, error)
	updateProductLineFn     func(ctx context.Context, pl *item.ItemProductLine) error
	deleteProductLineFn     func(ctx context.Context, id string, deletedBy string) error
	findAllProductLinesFn   func(ctx context.Context, params item.ProductLineListParams) ([]item.ItemProductLine, int64, error)
}

func (m *mockCategoryProductLineRepo) FindCategoryByCode(ctx context.Context, code string) (*item.ItemCategory, error) {
	if m.findCategoryByCodeFn != nil {
		return m.findCategoryByCodeFn(ctx, code)
	}
	return nil, item.ErrCategoryNotFound
}

func (m *mockCategoryProductLineRepo) CreateCategory(ctx context.Context, cat *item.ItemCategory) error {
	if m.createCategoryFn != nil {
		return m.createCategoryFn(ctx, cat)
	}
	return nil
}

func (m *mockCategoryProductLineRepo) FindCategoryByID(ctx context.Context, id string) (*item.ItemCategory, error) {
	if m.findCategoryByIDFn != nil {
		return m.findCategoryByIDFn(ctx, id)
	}
	return nil, item.ErrCategoryNotFound
}

func (m *mockCategoryProductLineRepo) UpdateCategory(ctx context.Context, cat *item.ItemCategory) error {
	if m.updateCategoryFn != nil {
		return m.updateCategoryFn(ctx, cat)
	}
	return nil
}

func (m *mockCategoryProductLineRepo) DeleteCategory(ctx context.Context, id string, deletedBy string) error {
	if m.deleteCategoryFn != nil {
		return m.deleteCategoryFn(ctx, id, deletedBy)
	}
	return nil
}

func (m *mockCategoryProductLineRepo) FindAllCategories(ctx context.Context, params item.CategoryListParams) ([]item.ItemCategory, int64, error) {
	if m.findAllCategoriesFn != nil {
		return m.findAllCategoriesFn(ctx, params)
	}
	return nil, 0, nil
}

func (m *mockCategoryProductLineRepo) FindProductLineByCode(ctx context.Context, code string) (*item.ItemProductLine, error) {
	if m.findProductLineByCodeFn != nil {
		return m.findProductLineByCodeFn(ctx, code)
	}
	return nil, item.ErrProductLineNotFound
}

func (m *mockCategoryProductLineRepo) CreateProductLine(ctx context.Context, pl *item.ItemProductLine) error {
	if m.createProductLineFn != nil {
		return m.createProductLineFn(ctx, pl)
	}
	return nil
}

func (m *mockCategoryProductLineRepo) FindProductLineByID(ctx context.Context, id string) (*item.ItemProductLine, error) {
	if m.findProductLineByIDFn != nil {
		return m.findProductLineByIDFn(ctx, id)
	}
	return nil, item.ErrProductLineNotFound
}

func (m *mockCategoryProductLineRepo) UpdateProductLine(ctx context.Context, pl *item.ItemProductLine) error {
	if m.updateProductLineFn != nil {
		return m.updateProductLineFn(ctx, pl)
	}
	return nil
}

func (m *mockCategoryProductLineRepo) DeleteProductLine(ctx context.Context, id string, deletedBy string) error {
	if m.deleteProductLineFn != nil {
		return m.deleteProductLineFn(ctx, id, deletedBy)
	}
	return nil
}

func (m *mockCategoryProductLineRepo) FindAllProductLines(ctx context.Context, params item.ProductLineListParams) ([]item.ItemProductLine, int64, error) {
	if m.findAllProductLinesFn != nil {
		return m.findAllProductLinesFn(ctx, params)
	}
	return nil, 0, nil
}

func TestCategoryService_CreateSuccessAndDuplicate(t *testing.T) {
	mockRepo := &mockCategoryProductLineRepo{
		findCategoryByCodeFn: func(ctx context.Context, code string) (*item.ItemCategory, error) {
			if code == "DUPLICATE" {
				return &item.ItemCategory{ID: "cat-1", Code: code}, nil
			}
			return nil, item.ErrCategoryNotFound
		},
	}

	service := item.NewCategoryService(mockRepo)

	// Test Duplicate
	_, err := service.Create(context.Background(), item.CreateCategoryRequest{
		Code:     "DUPLICATE",
		Name:     "Test Cat",
		ItemType: enums.ItemTypeMedication,
	}, "tester")
	if !errors.Is(err, item.ErrCategoryCodeAlreadyExists) {
		t.Fatalf("expected ErrCategoryCodeAlreadyExists, got %v", err)
	}

	// Test Success
	res, err := service.Create(context.Background(), item.CreateCategoryRequest{
		Code:     "NEW-CAT",
		Name:     "Kategori Baru",
		ItemType: enums.ItemTypeMedication,
	}, "tester")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if res.Code != "NEW-CAT" {
		t.Errorf("expected code NEW-CAT, got %s", res.Code)
	}
}

func TestProductLineService_CreateSuccessAndDuplicate(t *testing.T) {
	mockRepo := &mockCategoryProductLineRepo{
		findProductLineByCodeFn: func(ctx context.Context, code string) (*item.ItemProductLine, error) {
			if code == "DUPLICATE" {
				return &item.ItemProductLine{ID: "pl-1", Code: code}, nil
			}
			return nil, item.ErrProductLineNotFound
		},
	}

	service := item.NewProductLineService(mockRepo)

	// Test Duplicate
	_, err := service.Create(context.Background(), item.CreateProductLineRequest{
		Code: "DUPLICATE",
		Name: "Test PL",
	}, "tester")
	if !errors.Is(err, item.ErrProductLineCodeAlreadyExists) {
		t.Fatalf("expected ErrProductLineCodeAlreadyExists, got %v", err)
	}

	// Test Success
	res, err := service.Create(context.Background(), item.CreateProductLineRequest{
		Code: "NEW-PL",
		Name: "Lini Produk Baru",
	}, "tester")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if res.Code != "NEW-PL" {
		t.Errorf("expected code NEW-PL, got %s", res.Code)
	}
}

type stubProductLineCOAValidator struct {
	validateFn func(ctx context.Context, code string) error
	calls      []string
}

func (s *stubProductLineCOAValidator) ValidatePostableCOA(ctx context.Context, code string) error {
	s.calls = append(s.calls, code)
	if s.validateFn != nil {
		return s.validateFn(ctx, code)
	}
	return nil
}

func TestProductLineService_COAValidation(t *testing.T) {
	strPtr := func(s string) *string { return &s }

	t.Run("normalizes whitespace COA to nil and trims valid COA on create", func(t *testing.T) {
		validator := &stubProductLineCOAValidator{}
		mockRepo := &mockCategoryProductLineRepo{}
		service := item.NewProductLineService(mockRepo, item.WithCOAValidator(validator))

		res, err := service.Create(context.Background(), item.CreateProductLineRequest{
			Code:                            "PL-NORM",
			Name:                            "Normalisasi COA",
			InventoryCOACode:                strPtr("  1141  "),
			CogsCOACode:                     strPtr("   "),
			PurchaseTaxCOACode:              strPtr(" 1141 "),
			PurchaseDiscountCOACode:         strPtr(""),
			AssetCOACode:                    strPtr("1211"),
			AssetAccumulationCOACode:        strPtr("   "),
			AssetDepreciationExpenseCOACode: strPtr(" 6211 "),
		}, "tester")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if res.InventoryCOACode == nil || *res.InventoryCOACode != "1141" {
			t.Fatalf("InventoryCOACode = %v, want 1141", res.InventoryCOACode)
		}
		if res.CogsCOACode != nil || res.PurchaseDiscountCOACode != nil || res.AssetAccumulationCOACode != nil {
			t.Fatalf("expected whitespace/empty COA codes to normalize to nil, got %+v", res)
		}
		if res.AssetCOACode == nil || *res.AssetCOACode != "1211" {
			t.Fatalf("AssetCOACode = %v, want 1211", res.AssetCOACode)
		}
		if len(validator.calls) != 3 {
			t.Fatalf("validator calls = %v, want 3 unique codes", validator.calls)
		}
	})

	t.Run("rejects COA longer than 50 chars", func(t *testing.T) {
		tooLong := "123456789012345678901234567890123456789012345678901" // 51 chars
		validator := &stubProductLineCOAValidator{}
		mockRepo := &mockCategoryProductLineRepo{}
		service := item.NewProductLineService(mockRepo, item.WithCOAValidator(validator))

		_, err := service.Create(context.Background(), item.CreateProductLineRequest{
			Code:             "PL-LONG",
			Name:             "COA Terlalu Panjang",
			InventoryCOACode: strPtr(tooLong),
		}, "tester")
		if !errors.Is(err, item.ErrInvalidProductLineCOA) {
			t.Fatalf("expected ErrInvalidProductLineCOA, got %v", err)
		}
		if len(validator.calls) != 0 {
			t.Fatalf("expected validator not to be called for overlong code, got %v", validator.calls)
		}
	})

	t.Run("rejects invalid COA on create and update", func(t *testing.T) {
		validator := &stubProductLineCOAValidator{
			validateFn: func(_ context.Context, code string) error {
				if code == "9999" {
					return errors.New("akun COA tidak ditemukan")
				}
				if code == "1100" {
					return errors.New("akun COA merupakan akun header (tidak postable)")
				}
				if code == "1199" {
					return errors.New("akun COA berstatus non-aktif")
				}
				return nil
			},
		}
		mockRepo := &mockCategoryProductLineRepo{
			findProductLineByIDFn: func(_ context.Context, id string) (*item.ItemProductLine, error) {
				return &item.ItemProductLine{ID: id, Code: "PL-1", Name: "Existing", IsActive: true}, nil
			},
		}
		service := item.NewProductLineService(mockRepo, item.WithCOAValidator(validator))

		for _, bad := range []string{"9999", "1100", "1199"} {
			_, err := service.Create(context.Background(), item.CreateProductLineRequest{
				Code:               "PL-BAD",
				Name:               "Bad Create",
				PurchaseTaxCOACode: strPtr(bad),
			}, "tester")
			if !errors.Is(err, item.ErrInvalidProductLineCOA) {
				t.Fatalf("create with COA %s: expected ErrInvalidProductLineCOA, got %v", bad, err)
			}

			_, err = service.Update(context.Background(), "pl-1", item.UpdateProductLineRequest{
				Code:         "PL-1",
				Name:         "Bad Update",
				AssetCOACode: strPtr(bad),
			}, "tester")
			if !errors.Is(err, item.ErrInvalidProductLineCOA) {
				t.Fatalf("update with COA %s: expected ErrInvalidProductLineCOA, got %v", bad, err)
			}
		}

		res, err := service.Update(context.Background(), "pl-1", item.UpdateProductLineRequest{
			Code:               "PL-1",
			Name:               "Good Update",
			PurchaseTaxCOACode: strPtr("1151"),
			AssetCOACode:       strPtr("1211"),
		}, "tester")
		if err != nil {
			t.Fatalf("unexpected error on valid update: %v", err)
		}
		if res.PurchaseTaxCOACode == nil || *res.PurchaseTaxCOACode != "1151" {
			t.Fatalf("PurchaseTaxCOACode = %v, want 1151", res.PurchaseTaxCOACode)
		}
	})
}

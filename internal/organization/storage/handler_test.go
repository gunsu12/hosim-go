package storage

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"hosim-go/pkg/enums"

	"github.com/gin-gonic/gin"
)

func TestStorageHandler_ErrorSanitizationAndStatusCodes(t *testing.T) {
	gin.SetMode(gin.TestMode)
	repo := newFakeStorageRepo()
	repo.items["virt-1"] = &Storage{
		ID:               "virt-1",
		Name:             "Virtual Transit",
		Type:             enums.StorageTypeVirtual,
		IsVirtualStorage: true,
		Location:         "Virtual",
	}
	svc := NewService(repo, WithTransactionManager(fakeTxManager{}))
	h := NewHandlerWithService(svc)

	router := gin.New()
	router.GET("/storages/:id", h.GetByID)
	router.POST("/storages", h.Create)
	router.DELETE("/storages/:id", h.Delete)

	// 1. Invalid JSON must return 400 with errors == nil (no Go struct/field leakage)
	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/storages", bytes.NewBufferString(`{"capacity":"not-a-number"}`))
	req.Header.Set("Content-Type", "application/json")
	router.ServeHTTP(w, req)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for invalid JSON, got %d body=%s", w.Code, w.Body.String())
	}
	var env map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &env); err != nil {
		t.Fatalf("invalid json response: %v", err)
	}
	if env["errors"] != nil {
		t.Fatalf("expected errors field to be nil/omitted, got %v", env["errors"])
	}

	// 2. Deleting virtual storage must return 422
	w = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodDelete, "/storages/virt-1", nil)
	router.ServeHTTP(w, req)
	if w.Code != http.StatusUnprocessableEntity {
		t.Fatalf("expected 422 deleting virtual storage, got %d body=%s", w.Code, w.Body.String())
	}

	// 3. Not found returns 404
	w = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/storages/missing-id", nil)
	router.ServeHTTP(w, req)
	if w.Code != http.StatusNotFound {
		t.Fatalf("expected 404 for missing storage, got %d body=%s", w.Code, w.Body.String())
	}
}

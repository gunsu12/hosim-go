package purchaseorder

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
)

type stubListService struct {
	Service
	gotParams ListParams
}

func (s *stubListService) List(_ context.Context, params ListParams) ([]POResponse, int64, error) {
	s.gotParams = params
	return nil, 0, nil
}

func TestHandlerList_MultiStatusParsing(t *testing.T) {
	gin.SetMode(gin.TestMode)

	cases := []struct {
		name         string
		query        string
		wantStatus   *POStatus
		wantStatuses []POStatus
	}{
		{
			name:       "single status",
			query:      "status=issued",
			wantStatus: ptrStatus(POStatusIssued),
		},
		{
			name:         "comma separated deduplicated",
			query:        "status=ISSUED,PARTIALLY_RECEIVED,issued",
			wantStatuses: []POStatus{POStatusIssued, POStatusPartiallyReceived},
		},
		{
			name:         "repeated query params with invalid ignored",
			query:        "status=ISSUED&status=INVALID&status=partially_received",
			wantStatuses: []POStatus{POStatusIssued, POStatusPartiallyReceived},
		},
		{
			name:  "only invalid status ignored",
			query: "status=NOPE",
		},
		{
			name:  "no status",
			query: "",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			stub := &stubListService{}
			h := NewHandler(stub)
			r := gin.New()
			r.GET("/purchase-orders", h.List)

			req := httptest.NewRequest(http.MethodGet, "/purchase-orders?"+tc.query, nil)
			rec := httptest.NewRecorder()
			r.ServeHTTP(rec, req)

			if rec.Code != http.StatusOK {
				t.Fatalf("status code = %d, want %d (body: %s)", rec.Code, http.StatusOK, rec.Body.String())
			}

			if tc.wantStatus != nil {
				if stub.gotParams.Status == nil || *stub.gotParams.Status != *tc.wantStatus {
					t.Fatalf("gotParams.Status = %v, want %v", stub.gotParams.Status, *tc.wantStatus)
				}
			} else if stub.gotParams.Status != nil {
				t.Fatalf("gotParams.Status = %v, want nil", *stub.gotParams.Status)
			}

			if len(stub.gotParams.Statuses) != len(tc.wantStatuses) {
				t.Fatalf("gotParams.Statuses = %v, want %v", stub.gotParams.Statuses, tc.wantStatuses)
			}
			for i := range tc.wantStatuses {
				if stub.gotParams.Statuses[i] != tc.wantStatuses[i] {
					t.Fatalf("gotParams.Statuses[%d] = %v, want %v", i, stub.gotParams.Statuses[i], tc.wantStatuses[i])
				}
			}
		})
	}
}

func ptrStatus(s POStatus) *POStatus {
	return &s
}

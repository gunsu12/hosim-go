package report

import (
	"context"
	"errors"
	"strings"
	"time"
)

var (
	ErrInvalidDateRange = errors.New("rentang tanggal laporan tidak valid (format YYYY-MM-DD dan from <= to)")
)

// Service mengelola query read-only laporan ringkasan pengadaan.
type Service interface {
	GetSummary(ctx context.Context, filter SummaryFilter) (*ProcurementSummaryResponse, error)
}

type service struct {
	repo Repository
}

// NewService membuat instance Service laporan pengadaan.
func NewService(repo Repository) Service {
	return &service{repo: repo}
}

func (s *service) GetSummary(ctx context.Context, filter SummaryFilter) (*ProcurementSummaryResponse, error) {
	now := time.Now().UTC()
	defaultFrom := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC)
	defaultTo := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)

	from := defaultFrom
	to := defaultTo
	var err error
	if f := strings.TrimSpace(filter.FromDate); f != "" {
		from, err = time.Parse("2006-01-02", f)
		if err != nil {
			return nil, ErrInvalidDateRange
		}
	}
	if t := strings.TrimSpace(filter.ToDate); t != "" {
		to, err = time.Parse("2006-01-02", t)
		if err != nil {
			return nil, ErrInvalidDateRange
		}
	}
	if from.After(to) {
		return nil, ErrInvalidDateRange
	}
	return s.repo.GetSummary(ctx, from, to, strings.TrimSpace(filter.SupplierID))
}

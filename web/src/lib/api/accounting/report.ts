import { authFetch } from '../client';
import type {
  ReportFilterDTO,
  IncomeStatementResponse,
  BalanceSheetResponse,
  CashFlowResponse,
  EquityChangesResponse,
} from '../../types/accounting/report';

// ==========================================
// ACCOUNTING: FINANCIAL REPORTING ENGINE API
// ==========================================

function buildReportQuery(params?: ReportFilterDTO): string {
  if (!params) return '';
  const q = new URLSearchParams();
  if (params.fiscal_period) q.set('fiscal_period', params.fiscal_period);
  if (params.start_date) q.set('start_date', params.start_date);
  if (params.end_date) q.set('end_date', params.end_date);
  if (params.level !== undefined && params.level > 0) {
    q.set('level', String(params.level));
  }
  if (params.compare_period) q.set('compare_period', params.compare_period);
  const str = q.toString();
  return str ? `?${str}` : '';
}

/**
 * Mengambil Laporan Laba Rugi (Income Statement)
 */
export async function getIncomeStatement(
  params?: ReportFilterDTO
): Promise<IncomeStatementResponse> {
  const res = await authFetch<IncomeStatementResponse>(
    `/accounting/reports/income-statement${buildReportQuery(params)}`
  );
  return res.data;
}

/**
 * Mengambil Laporan Posisi Keuangan / Neraca (Balance Sheet)
 */
export async function getBalanceSheet(
  params?: ReportFilterDTO
): Promise<BalanceSheetResponse> {
  const res = await authFetch<BalanceSheetResponse>(
    `/accounting/reports/balance-sheet${buildReportQuery(params)}`
  );
  return res.data;
}

/**
 * Mengambil Laporan Arus Kas (Statement of Cash Flows)
 */
export async function getCashFlow(
  params?: ReportFilterDTO
): Promise<CashFlowResponse> {
  const res = await authFetch<CashFlowResponse>(
    `/accounting/reports/cash-flow${buildReportQuery(params)}`
  );
  return res.data;
}

/**
 * Mengambil Laporan Perubahan Ekuitas (Statement of Changes in Equity)
 */
export async function getEquityChanges(
  params?: ReportFilterDTO
): Promise<EquityChangesResponse> {
  const res = await authFetch<EquityChangesResponse>(
    `/accounting/reports/equity-changes${buildReportQuery(params)}`
  );
  return res.data;
}

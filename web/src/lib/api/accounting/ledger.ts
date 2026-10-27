import { authFetch } from '../client';
import type {
  LedgerAccountRecord,
  TrialBalanceResult,
  LedgerFilterDTO
} from '../../types/accounting/ledger';

// ==========================================
// ACCOUNTING: GENERAL LEDGER & TRIAL BALANCE API
// ==========================================

/**
 * Mengambil data Buku Besar (General Ledger) untuk satu akun spesifik
 */
export async function getAccountLedger(
  accountIdOrCode: string,
  params?: LedgerFilterDTO
): Promise<LedgerAccountRecord> {
  const q = new URLSearchParams();
  if (params?.start_date) q.set('start_date', params.start_date);
  if (params?.end_date) q.set('end_date', params.end_date);
  if (params?.fiscal_period) q.set('fiscal_period', params.fiscal_period);

  const queryStr = q.toString() ? `?${q.toString()}` : '';
  const res = await authFetch<LedgerAccountRecord>(
    `/accounting/ledger/${encodeURIComponent(accountIdOrCode)}${queryStr}`
  );
  return res.data;
}

/**
 * Mengambil Neraca Saldo (Trial Balance) seluruh akun
 */
export async function getTrialBalance(
  params?: LedgerFilterDTO
): Promise<TrialBalanceResult> {
  const q = new URLSearchParams();
  if (params?.start_date) q.set('start_date', params.start_date);
  if (params?.end_date) q.set('end_date', params.end_date);
  if (params?.fiscal_period) q.set('fiscal_period', params.fiscal_period);

  const queryStr = q.toString() ? `?${q.toString()}` : '';
  const res = await authFetch<TrialBalanceResult>(
    `/accounting/trial-balance${queryStr}`
  );
  return res.data;
}

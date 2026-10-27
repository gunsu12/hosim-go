import { authFetch } from '../client';
import type {
  JournalRecord,
  JournalListParams,
  JournalListResult,
  CreateJournalDTO,
  UpdateJournalDTO,
  ReverseJournalDTO,
  BulkPostJournalsDTO,
  BulkPostJournalsResult
} from '../../types/accounting/journal';

// ==========================================
// ACCOUNTING: JOURNALS & VOUCHERS API
// ==========================================

/**
 * Mengambil daftar jurnal terpaginasi dengan filter pencarian, status, tipe, dan periode
 */
export async function listJournals(params?: JournalListParams): Promise<JournalListResult> {
  const q = new URLSearchParams();
  if (params?.page) q.set('page', String(params.page));
  if (params?.limit) q.set('limit', String(params.limit));
  if (params?.search) q.set('search', params.search);
  if (params?.start_date) q.set('start_date', params.start_date);
  if (params?.end_date) q.set('end_date', params.end_date);
  if (params?.fiscal_period) q.set('fiscal_period', params.fiscal_period);
  if (params?.status) q.set('status', params.status);
  if (params?.entry_type) q.set('entry_type', params.entry_type);

  const queryStr = q.toString() ? `?${q.toString()}` : '';
  const res = await authFetch<JournalRecord[]>(`/accounting/journals${queryStr}`);
  return {
    items: res.data || [],
    total: res.meta?.total ?? (res.data ? res.data.length : 0),
    page: res.meta?.page ?? params?.page ?? 1,
    limit: res.meta?.limit ?? params?.limit ?? 10
  };
}

/**
 * Mengambil detail lengkap voucher jurnal beserta seluruh rincian baris debit/kredit
 */
export async function getJournalById(id: string): Promise<JournalRecord> {
  const res = await authFetch<JournalRecord>(`/accounting/journals/${encodeURIComponent(id)}`);
  return res.data;
}

/**
 * Membuat draf voucher jurnal baru
 */
export async function createDraftJournal(payload: CreateJournalDTO): Promise<JournalRecord> {
  const res = await authFetch<JournalRecord>('/accounting/journals', {
    method: 'POST',
    body: JSON.stringify(payload),
  });
  return res.data;
}

/**
 * Memperbarui isi draf voucher jurnal (hanya boleh bila status masih DRAFT)
 */
export async function updateDraftJournal(id: string, payload: UpdateJournalDTO): Promise<JournalRecord> {
  const res = await authFetch<JournalRecord>(`/accounting/journals/${encodeURIComponent(id)}`, {
    method: 'PUT',
    body: JSON.stringify(payload),
  });
  return res.data;
}

/**
 * Menghapus draf voucher jurnal (hanya boleh bila status masih DRAFT)
 */
export async function deleteDraftJournal(id: string): Promise<void> {
  await authFetch<null>(`/accounting/journals/${encodeURIComponent(id)}`, {
    method: 'DELETE',
  });
}

/**
 * Mengesahkan draf jurnal ke Buku Besar (POSTED)
 */
export async function postJournalToGL(id: string): Promise<JournalRecord> {
  const res = await authFetch<JournalRecord>(`/accounting/journals/${encodeURIComponent(id)}/post`, {
    method: 'POST',
  });
  return res.data;
}

/**
 * Membatalkan jurnal POSTED dengan menerbitkan jurnal pembalik (REVERSED)
 */
export async function reversePostedJournal(id: string, payload: ReverseJournalDTO): Promise<JournalRecord> {
  const res = await authFetch<JournalRecord>(`/accounting/journals/${encodeURIComponent(id)}/reverse`, {
    method: 'POST',
    body: JSON.stringify(payload),
  });
  return res.data;
}

/**
 * Mengesahkan banyak draf voucher jurnal ke Buku Besar sekaligus (POSTED)
 */
export async function bulkPostJournalsToGL(journalIds: string[]): Promise<BulkPostJournalsResult> {
  const res = await authFetch<BulkPostJournalsResult>('/accounting/journals/bulk-post', {
    method: 'POST',
    body: JSON.stringify({ journal_ids: journalIds }),
  });
  return res.data;
}


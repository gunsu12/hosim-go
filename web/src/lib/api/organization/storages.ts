import { authFetch } from '../client';
import type {
  MasterStorageRecord,
  CreateStorageDTO,
  UpdateStorageDTO,
  StorageQueryParams,
} from '../../types/master/storage';

export interface StorageListMeta {
  current_page: number;
  per_page: number;
  total_items: number;
  total_pages: number;
}

export interface StorageListResult {
  data: MasterStorageRecord[];
  meta?: StorageListMeta;
}

export async function getStorages(params?: StorageQueryParams): Promise<StorageListResult> {
  const q = new URLSearchParams();
  if (params?.search) q.set('search', params.search);
  if (params?.storage_type) q.set('storage_type', params.storage_type);
  if (params?.departement_id) q.set('departement_id', params.departement_id);
  if (params?.exclude_virtual) q.set('exclude_virtual', 'true');
  if (params?.page) q.set('page', String(params.page));
  if (params?.limit) q.set('limit', String(params.limit));
  const qs = q.toString() ? `?${q.toString()}` : '';
  const res = await authFetch<MasterStorageRecord[]>(`/storages${qs}`);
  return {
    data: res.data ?? [],
    meta: res.meta,
  };
}

export async function getStorageById(id: string): Promise<MasterStorageRecord> {
  const res = await authFetch<MasterStorageRecord>(`/storages/${encodeURIComponent(id)}`);
  return res.data;
}

export async function createStorage(payload: CreateStorageDTO): Promise<MasterStorageRecord> {
  const res = await authFetch<MasterStorageRecord>('/storages', {
    method: 'POST',
    body: JSON.stringify(payload),
  });
  return res.data;
}

export async function updateStorage(id: string, payload: UpdateStorageDTO): Promise<MasterStorageRecord> {
  const res = await authFetch<MasterStorageRecord>(`/storages/${encodeURIComponent(id)}`, {
    method: 'PUT',
    body: JSON.stringify(payload),
  });
  return res.data;
}

export async function deleteStorage(id: string): Promise<void> {
  await authFetch<null>(`/storages/${encodeURIComponent(id)}`, {
    method: 'DELETE',
  });
}

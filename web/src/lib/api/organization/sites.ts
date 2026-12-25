import { authFetch } from '../client';
import type {
  SiteRecord,
  CreateSiteDTO,
  UpdateSiteDTO,
  SiteType,
  CloneSetupDTO,
  CloneSetupResult,
} from '../../types/master/site';

export interface SiteListParams {
  search?: string;
  site_type?: SiteType | '';
  is_active?: boolean;
  page?: number;
  limit?: number;
}

export interface SiteListResult {
  data: SiteRecord[];
  meta?: {
    current_page: number;
    per_page: number;
    total_items: number;
    total_pages: number;
  };
}

export async function getSites(params?: SiteListParams): Promise<SiteListResult> {
  const q = new URLSearchParams();
  if (params?.search) q.set('search', params.search);
  if (params?.site_type) q.set('site_type', params.site_type);
  if (params?.is_active !== undefined) q.set('is_active', String(params.is_active));
  if (params?.page) q.set('page', String(params.page));
  if (params?.limit) q.set('limit', String(params.limit));
  const queryStr = q.toString() ? `?${q.toString()}` : '';
  const res = await authFetch<SiteRecord[]>(`/sites${queryStr}`);
  return {
    data: Array.isArray(res.data) ? res.data : [],
    meta: res.meta,
  };
}

export async function getSiteById(id: string): Promise<SiteRecord> {
  const res = await authFetch<SiteRecord>(`/sites/${id}`);
  return res.data;
}

export async function createSite(payload: CreateSiteDTO): Promise<SiteRecord> {
  const res = await authFetch<SiteRecord>('/sites', {
    method: 'POST',
    body: JSON.stringify(payload),
  });
  return res.data;
}

export async function updateSite(id: string, payload: UpdateSiteDTO): Promise<SiteRecord> {
  const res = await authFetch<SiteRecord>(`/sites/${id}`, {
    method: 'PUT',
    body: JSON.stringify(payload),
  });
  return res.data;
}

export async function deleteSite(id: string): Promise<void> {
  await authFetch<null>(`/sites/${id}`, {
    method: 'DELETE',
  });
}

export async function cloneSiteSetup(
  targetSiteId: string,
  payload: CloneSetupDTO
): Promise<CloneSetupResult> {
  const res = await authFetch<CloneSetupResult>(`/sites/${targetSiteId}/clone-setup`, {
    method: 'POST',
    body: JSON.stringify(payload),
  });
  return res.data;
}

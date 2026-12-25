export type StorageType = 'central' | 'depo' | 'cabinet' | 'virtual';

export interface MasterStorageRecord {
  id: string;
  departement_id?: string | null;
  departement_name?: string | null;
  name: string;
  storage_type: StorageType;
  is_virtual_storage: boolean;
  capacity: number;
  storage_parent_id?: string | null;
  storage_parent_name?: string | null;
  location: string;
  created_at: string;
  updated_at: string;
}

export interface CreateStorageDTO {
  departement_id?: string | null;
  name: string;
  storage_type: StorageType;
  is_virtual_storage?: boolean;
  capacity: number;
  storage_parent_id?: string | null;
  location: string;
}

export interface UpdateStorageDTO {
  departement_id?: string | null;
  name: string;
  storage_type: StorageType;
  is_virtual_storage?: boolean;
  capacity: number;
  storage_parent_id?: string | null;
  location: string;
}

export interface StorageQueryParams {
  search?: string;
  storage_type?: StorageType | '';
  departement_id?: string;
  exclude_virtual?: boolean;
  page?: number;
  limit?: number;
}

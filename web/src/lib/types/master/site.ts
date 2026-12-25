export type SiteType = 'RSU' | 'RSIA' | 'RSK' | 'KLINIK';
export type HospitalClass = 'A' | 'B' | 'C' | 'D' | 'NON_KELAS';

export interface SiteRecord {
  id: string;
  code: string;
  name: string;
  site_type: SiteType;
  hospital_class: HospitalClass;
  kemenkes_code?: string;
  bpjs_ppk_code?: string;
  ihs_organization_id?: string;
  npwp?: string;
  address?: string;
  city?: string;
  province?: string;
  phone?: string;
  email?: string;
  timezone: string;
  is_default: boolean;
  is_active: boolean;
  created_at: string;
  updated_at: string;
}

export interface CreateSiteDTO {
  code: string;
  name: string;
  site_type: SiteType;
  hospital_class: HospitalClass;
  kemenkes_code?: string;
  bpjs_ppk_code?: string;
  ihs_organization_id?: string;
  npwp?: string;
  address?: string;
  city?: string;
  province?: string;
  phone?: string;
  email?: string;
  timezone?: string;
  is_default?: boolean;
  is_active?: boolean;
}

export interface UpdateSiteDTO extends CreateSiteDTO {}

export interface CloneSetupDTO {
  source_site_id: string;
  clone_coa: boolean;
  clone_item_categories: boolean;
  clone_product_lines: boolean;
  clone_items: boolean;
  clone_tariff_components: boolean;
}

export interface CloneSetupEntityCount {
  copied: number;
  skipped: number;
}

export interface CloneSetupResult {
  source_site_id: string;
  target_site_id: string;
  coa: CloneSetupEntityCount;
  item_categories: CloneSetupEntityCount;
  product_lines: CloneSetupEntityCount;
  items: CloneSetupEntityCount;
  tariff_components: CloneSetupEntityCount;
}

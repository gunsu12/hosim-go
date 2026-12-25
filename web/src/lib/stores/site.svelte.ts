import { getSites } from '$lib/api/organization/sites';
import { ACTIVE_SITE_STORAGE_KEY } from '$lib/api/client';
import type { SiteRecord } from '$lib/types/master/site';
import { auth } from './auth.svelte';

function readStoredSiteId(): string {
  try {
    return localStorage.getItem(ACTIVE_SITE_STORAGE_KEY) || '';
  } catch {
    return '';
  }
}

function writeStoredSiteId(id: string): void {
  try {
    if (id) {
      localStorage.setItem(ACTIVE_SITE_STORAGE_KEY, id);
    } else {
      localStorage.removeItem(ACTIVE_SITE_STORAGE_KEY);
    }
  } catch {
    // Abaikan error penyimpanan browser
  }
}

export function createSiteStore() {
  let sites = $state<SiteRecord[]>([]);
  let activeSiteId = $state<string>(readStoredSiteId());
  let isLoading = $state<boolean>(false);
  let loaded = false;

  let activeSite = $derived(sites.find((s) => s.id === activeSiteId) ?? null);

  async function loadSites(force = false): Promise<void> {
    if (!auth.isAuthenticated || !auth.hasRole('ADMIN')) {
      return;
    }
    if (loaded && !force) {
      return;
    }
    isLoading = true;
    try {
      const res = await getSites({ limit: 200 });
      sites = res.data;
      loaded = true;

      const currentStored = readStoredSiteId();
      const validStored = sites.find((s) => s.id === currentStored);
      if (validStored) {
        activeSiteId = validStored.id;
        return;
      }

      const userSite = auth.user?.site_id
        ? sites.find((s) => s.id === auth.user?.site_id)
        : undefined;
      const defaultSite = sites.find((s) => s.is_default && s.is_active) ?? sites[0];
      const next = userSite ?? defaultSite;
      if (next) {
        activeSiteId = next.id;
        writeStoredSiteId(next.id);
      } else {
        activeSiteId = '';
        writeStoredSiteId('');
      }
    } catch (err) {
      console.error('Gagal memuat daftar site:', err);
    } finally {
      isLoading = false;
    }
  }

  function setActiveSite(id: string): void {
    activeSiteId = id;
    writeStoredSiteId(id);
  }

  function reset(): void {
    sites = [];
    activeSiteId = '';
    loaded = false;
    writeStoredSiteId('');
  }

  return {
    get sites(): SiteRecord[] {
      return sites;
    },
    get activeSiteId(): string {
      return activeSiteId;
    },
    get activeSite(): SiteRecord | null {
      return activeSite;
    },
    get isLoading(): boolean {
      return isLoading;
    },
    loadSites,
    setActiveSite,
    reset,
  };
}

export const siteStore = createSiteStore();

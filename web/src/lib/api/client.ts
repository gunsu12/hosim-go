const API_BASE = '/api/v1';
const STORAGE_KEY = 'hosim_auth_session';
const ACTIVE_SITE_STORAGE_KEY = 'hosim_active_site_id';

export { API_BASE, STORAGE_KEY, ACTIVE_SITE_STORAGE_KEY };

export function getActiveSiteId(): string | null {
  try {
    return localStorage.getItem(ACTIVE_SITE_STORAGE_KEY);
  } catch {
    return null;
  }
}

function getSessionRole(): string | null {
  try {
    const raw = localStorage.getItem(STORAGE_KEY);
    if (!raw) return null;
    const parsed = JSON.parse(raw);
    return parsed?.user?.role ? String(parsed.user.role).toUpperCase() : null;
  } catch {
    return null;
  }
}

export interface ApiResponse<T> {
  success: boolean;
  message: string;
  data: T;
  meta?: any;
  errors?: any;
}

export interface PaginatedData<T> {
  data: T[];
  count: number;
}

export interface HealthResponse {
  status: 'success' | 'error';
  message: string;
  data?: {
    app_name: string;
    env: string;
    database: string;
    driver: string;
    timestamp: string;
  };
  error?: string;
}

export function getToken(): string | null {
  try {
    const raw = localStorage.getItem(STORAGE_KEY);
    if (raw) {
      const parsed = JSON.parse(raw);
      return parsed.access_token || null;
    }
  } catch (e) {
    console.error('Failed to read token from storage', e);
  }
  return null;
}

let refreshPromise: Promise<string | null> | null = null;

export async function refreshAuthToken(): Promise<string | null> {
  const raw = localStorage.getItem(STORAGE_KEY);
  if (!raw) return null;

  let session: any = null;
  try {
    session = JSON.parse(raw);
  } catch {
    return null;
  }

  const refreshToken = session?.refresh_token;
  if (!refreshToken) {
    localStorage.removeItem(STORAGE_KEY);
    if (typeof window !== 'undefined') {
      window.dispatchEvent(new CustomEvent('hosim:session-expired'));
    }
    return null;
  }

  try {
    const res = await fetch(`${API_BASE}/auth/refresh`, {
      method: 'POST',
      headers: {
        'Accept': 'application/json',
        'Content-Type': 'application/json',
      },
      body: JSON.stringify({ refresh_token: refreshToken }),
    });

    const json = await res.json();
    if (!res.ok || !json.success || !json.data) {
      console.warn('[AUTH] Sesi login telah berakhir. Silakan login kembali.');
      localStorage.removeItem(STORAGE_KEY);
      if (typeof window !== 'undefined') {
        window.dispatchEvent(new CustomEvent('hosim:session-expired'));
      }
      return null;
    }

    const newSession = json.data;
    localStorage.setItem(STORAGE_KEY, JSON.stringify(newSession));
    if (typeof window !== 'undefined') {
      window.dispatchEvent(new CustomEvent('hosim:session-refreshed', { detail: newSession }));
    }
    return newSession.access_token;
  } catch (err) {
    console.error('[AUTH] Gagal memperbarui token:', err);
    return null;
  }
}

export async function authFetch<T>(endpoint: string, options: RequestInit = {}): Promise<ApiResponse<T>> {
  let token = getToken();
  const headers: Record<string, string> = {
    'Accept': 'application/json',
    ...((options.headers as Record<string, string>) || {}),
  };

  if (token) {
    headers['Authorization'] = `Bearer ${token}`;
  }

  // Untuk role ADMIN, teruskan header X-Site-ID dari site switcher aktif
  const role = getSessionRole();
  const activeSiteId = getActiveSiteId();
  if (role === 'ADMIN' && activeSiteId && !headers['X-Site-ID']) {
    headers['X-Site-ID'] = activeSiteId;
  }

  if (options.body && !(options.body instanceof FormData) && !headers['Content-Type']) {
    headers['Content-Type'] = 'application/json';
  }

  let res = await fetch(`${API_BASE}${endpoint}`, {
    ...options,
    headers,
  });

  // Jika response 401 Unauthorized (token kedaluwarsa), lakukan refresh token secara otomatis
  if (res.status === 401 && !endpoint.includes('/auth/login') && !endpoint.includes('/auth/refresh')) {
    if (!refreshPromise) {
      refreshPromise = refreshAuthToken().finally(() => {
        refreshPromise = null;
      });
    }

    const newToken = await refreshPromise;
    if (newToken) {
      // Retry request yang gagal dengan access token yang baru
      headers['Authorization'] = `Bearer ${newToken}`;
      res = await fetch(`${API_BASE}${endpoint}`, {
        ...options,
        headers,
      });
    }
  }

  let json: any;
  try {
    json = await res.json();
  } catch {
    json = { success: false, message: `Server error (${res.status})` };
  }

  if (!res.ok) {
    const errorMsg = json?.message || json?.error || `HTTP error ${res.status}`;
    throw new Error(errorMsg);
  }

  return json;
}

export async function checkBackendHealth(): Promise<HealthResponse> {
  try {
    const res = await fetch(`${API_BASE}/health`, {
      headers: { 'Accept': 'application/json' }
    });
    if (!res.ok) throw new Error(`HTTP ${res.status}`);
    const json = await res.json();
    return {
      status: 'success',
      message: json.message || 'HOSIM-GO Backend running',
      data: json.data
    };
  } catch (err) {
    return {
      status: 'error',
      message: 'Tidak dapat terhubung ke Backend Go Gin',
      error: err instanceof Error ? err.message : String(err)
    };
  }
}

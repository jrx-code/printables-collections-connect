import { ApiError, type Method, type OperationRequest, type Transport } from '@prusa/connect';
import type { ModuleHost } from '@prusa/connect-ui/slots';

export interface Model {
  id: string;
  url: string;
  title: string;
  estimate?: PrintEstimate;
}

export interface Collection {
  name: string;
  models: string[];
  source?: string;
}

export interface ProfileRow { id: string; name: string; count: number; image: string }
export interface Profile { id: string; name: string; handle: string; avatar: string; collections: ProfileRow[] }

export interface Library {
  saved?: string[];
  collections: Collection[];
  models: Record<string, Model>;
}

export interface PartLink {
  id: number;
  folder: number;
}

export type PartsLinks = Record<string, PartLink>;

export interface ModelFile { id: string; name: string; fileSize: number }
export interface ModelDetails { name: string; summary: string; author: string; license: string; files: ModelFile[] }
export interface PrintEstimate {
  file?: string; name?: string; seconds: number; grams: number; nozzle: number; tool: number;
  material: string; brand: string; preset: string; plate: string; date: string;
}
export interface PrinterTool { number: number; nozzle: number; material: string; color?: string }
export interface PrintTarget { id: string; name: string; tools: PrinterTool[] }
export interface PrintOptions { files: ModelFile[]; printers: PrintTarget[]; storage: string }
export interface SliceJob {
  id: string;
  state: 'queued' | 'running' | 'failed' | 'done' | 'canceled';
  progress: number;
  ready: boolean;
  sent: boolean;
  estimate?: PrintEstimate;
  result?: { storage: string; path: string; estimated_seconds?: number; filament_g?: number };
}
export interface PrintChoice {
  device: string;
  tool: number;
  material: string;
  brand: string;
  plate: string;
  preset: string;
  file: string;
  upload?: string;
  upload_name?: string;
}

export const collectionApi = (host: ModuleHost, signal: AbortSignal) => {
  const root = `/api/v1/modules/${encodeURIComponent(host.namespace)}`;
  const transport: Transport = host.client.transport;
  const call = <T>(id: string, method: Method, path: string, request: OperationRequest = {}): Promise<T> =>
    transport.call<T>({
      id, method, path: `${root}${path}`, response: 'json', anonymous: false,
      ...(request.body ? { body: 'application/json' } : {}),
    }, request, signal);

  return {
    profile: (profile: string) => call<Profile>('profile-preview', 'POST', '/profile-preview', { body: { profile } }),
    merge: (handle: string, id: string) => call<Library>('profile-import', 'POST', '/profile-import', { body: { handle, id } }),
    previewCollection: (url: string) =>
      call<{name: string; url: string; models: string[]}>('preview-printables-collection', 'POST', '/collection-preview', { body: { url } }),
    details: (id: string) => call<ModelDetails>('model-details', 'GET', '/models/{id}/details', { path: { id } }),
    printOptions: (id: string) => call<PrintOptions>('print-options', 'GET', '/models/{id}/print-options', { path: { id } }),
    preparePrint: (id: string, choice: PrintChoice) =>
      call<SliceJob>('prepare-print', 'POST', '/models/{id}/prepare-print', { path: { id }, body: choice }),
    printJob: (job: string) => call<SliceJob>('print-job', 'GET', '/print-jobs/{job}', { path: { job } }),
    dispatchPrint: (job: string, action: 'print' | 'queue') =>
      call<SliceJob>('dispatch-print', 'POST', '/print-jobs/{job}', { path: { job }, body: { action } }),
    library: () => call<Library>('get-library', 'GET', '/library'),
    saveProject: (id: string) => call<Library>('save-project', 'POST', '/models/{id}/save', { path: { id } }),
    thumbnails: (ids: string[]) => call<Record<string, string>>('model-thumbnails', 'POST', '/thumbnails', { body: { ids } }),
    links: () => call<PartsLinks>('get-parts-links', 'GET', '/parts-links'),
    import: (name: string, links: string, replace: boolean, source: string) =>
      call<Library>('import-links', 'POST', '/imports', { body: { name, links, replace, ...(source ? { source } : {}) } }),
    save: (id: string) => call<{part: PartLink; created: boolean}>('save-part', 'POST', '/models/{id}/part', { path: { id } }),
  };
};

export const partsHref = ({ id, folder }: PartLink) => {
  const search = new URLSearchParams({ part: String(id) });
  if (folder > 0) search.set('folder', String(folder));
  return `/m/com.github.aux.prusa3d.parts/parts?${search}`;
};

const codes = new Set([
  'INVALID_NAME', 'INVALID_LINK', 'TOO_MANY_LINKS', 'NO_LINKS', 'LIBRARY_LIMIT',
  'IMPORT_TOO_LARGE', 'PARTS_UNAVAILABLE', 'PARTS_FORBIDDEN', 'PARTS_FAILED',
  'DUPLICATE_PARTS', 'SAVED_LIMIT', 'MODEL_MISSING', 'INVALID_SOURCE', 'COLLECTION_NAME_TAKEN',
  'DOWNLOAD_IN_BROWSER', 'SLICING_UNAVAILABLE', 'SLICING_FAILED', 'SLICING_BUSY',
  'INVALID_MODEL_FILE', 'PROJECT_FAILED', 'TOOL_CHANGED', 'PRINT_JOB_EXPIRED',
  'PRINTER_NOT_READY', 'PRINT_NOT_SENT', 'PERMISSION', 'PRINTABLES_FAILED', 'PRINTABLES_UNAVAILABLE', 'PRINTABLES_LIMIT', 'INVALID_PROFILE', 'PROFILE_MISSING',
]);

export const message = (host: ModuleHost, error: unknown) => {
  if (error instanceof ApiError) {
    const code = error.code?.match(/^printables-collections\/([A-Z_]+)$/u)?.[1];
    if (code && codes.has(code)) {
      const line = error.params.line;
      return host.t(`error.${code.toLowerCase()}`, typeof line === 'number' ? { line } : undefined);
    }
    if (error.status === 401 || error.status === 403) return host.t('error.permission');
  }
  return host.t('error.general');
};

export const estimateText = (t: ModuleHost['t'], estimate: PrintEstimate) => {
  const values = [];
  if (estimate.seconds > 0) {
    const mins = Math.ceil(estimate.seconds / 60);
    values.push(mins < 60 ? t('details.minutes', { minutes: mins })
      : t('details.hours', { hours: Math.floor(mins / 60), minutes: mins % 60 }));
  }
  if (estimate.grams > 0) values.push(t('details.weight', { grams: estimate.grams.toFixed(1), material: estimate.material }));
  return [...values, t('details.tool', { tool: estimate.tool, nozzle: estimate.nozzle }),
    estimate.preset === 'hq' ? 'Super HQ' : 'Draft', estimate.brand === 'prusament' ? 'Prusament' : t('printing.generic'),
    estimate.plate === 'cryogrip' ? 'CryoGrip' : t('printing.standard')].join(' · ');
};

// Problem Details(API 설계 2.10절) → ApiError. title·detail은 화면에 쓰지 않으므로 옮기지 않는다(CODE-07).

export type FieldErrorItem = {
  field: string;
  code: string;
  params?: Record<string, unknown>;
};

// ApiError에 직접 옮기는 필드. 나머지 최상위 필드는 extensions로 보존한다
const KNOWN_KEYS = new Set([
  'type',
  'title',
  'status',
  'code',
  'detail',
  'instance',
  'requestId',
  'errors',
]);

export class ApiError extends Error {
  readonly status: number;
  readonly code: string;
  readonly errors: FieldErrorItem[];
  readonly requestId: string | undefined;
  readonly retryAfterSeconds?: number;
  readonly extensions: Record<string, unknown>;

  constructor(init: {
    status: number;
    code: string;
    errors?: FieldErrorItem[];
    requestId?: string;
    retryAfterSeconds?: number;
    extensions?: Record<string, unknown>;
  }) {
    super(init.code);
    this.name = 'ApiError';
    this.status = init.status;
    this.code = init.code;
    this.errors = init.errors ?? [];
    this.requestId = init.requestId;
    if (init.retryAfterSeconds !== undefined) this.retryAfterSeconds = init.retryAfterSeconds;
    this.extensions = init.extensions ?? {};
  }
}

/** 네트워크 실패(응답 없음)용 오류. */
export function networkError(): ApiError {
  return new ApiError({ status: 0, code: 'NETWORK_ERROR' });
}

const isRecord = (v: unknown): v is Record<string, unknown> =>
  typeof v === 'object' && v !== null && !Array.isArray(v);

function parseFieldErrors(raw: unknown): FieldErrorItem[] {
  if (!Array.isArray(raw)) return [];
  const items: FieldErrorItem[] = [];
  for (const e of raw as unknown[]) {
    if (!isRecord(e) || typeof e.field !== 'string' || typeof e.code !== 'string') continue;
    items.push(
      isRecord(e.params)
        ? { field: e.field, code: e.code, params: e.params }
        : { field: e.field, code: e.code },
    );
  }
  return items;
}

export async function toApiError(res: Response): Promise<ApiError> {
  const headerRequestId = res.headers.get('X-Request-Id') ?? undefined;
  const contentType = res.headers.get('Content-Type') ?? '';
  let body: unknown;
  if (contentType.includes('application/problem+json')) {
    try {
      body = await res.json();
    } catch {
      body = undefined;
    }
  }
  if (!isRecord(body) || typeof body.code !== 'string') {
    return new ApiError({ status: res.status, code: 'INTERNAL_ERROR', requestId: headerRequestId });
  }
  const extensions: Record<string, unknown> = {};
  for (const [k, v] of Object.entries(body)) {
    if (!KNOWN_KEYS.has(k)) extensions[k] = v;
  }
  const retryAfter = extensions.retryAfterSeconds;
  return new ApiError({
    status: typeof body.status === 'number' ? body.status : res.status,
    code: body.code,
    errors: parseFieldErrors(body.errors),
    requestId: typeof body.requestId === 'string' ? body.requestId : headerRequestId,
    ...(typeof retryAfter === 'number' ? { retryAfterSeconds: retryAfter } : {}),
    extensions,
  });
}

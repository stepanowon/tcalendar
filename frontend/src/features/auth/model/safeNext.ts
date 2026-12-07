// 로그인 뒤 돌아갈 경로(Q-172). 같은 출처의 내부 경로만 허용해 오픈 리디렉트를 막는다.

const BASE = 'http://tcalendar.invalid';

/** 허용하는 `next` 값이면 경로(쿼리·해시 포함)를, 아니면 null을 돌려준다. */
export function safeNextPath(raw: string | null | undefined): string | null {
  if (!raw || !raw.startsWith('/')) return null;
  // 프로토콜 상대(//host), 역슬래시(/\host), 제어 문자는 브라우저가 다른 출처로 해석할 수 있다
  if (raw.startsWith('//') || raw.includes('\\')) return null;
  // eslint-disable-next-line no-control-regex
  if (/[\u0000-\u001f\u007f]/.test(raw)) return null;
  try {
    const url = new URL(raw, BASE);
    if (url.origin !== BASE) return null;
    return `${url.pathname}${url.search}${url.hash}`;
  } catch {
    return null;
  }
}

/** 로그인 화면 주소. 원래 가려던 경로가 있으면 `next`로 싣는다. */
export function loginPath(options: { next?: string | null; done?: LoginDone } = {}): string {
  const params = new URLSearchParams();
  const next = safeNextPath(options.next);
  if (next) params.set('next', next);
  if (options.done) params.set('done', options.done);
  const query = params.toString();
  return query ? `/login?${query}` : '/login';
}

/** 로그인 화면 상단 결과 안내의 종류(SCR-01 ⑧). */
export type LoginDone = 'verified' | 'reset' | 'withdrawn' | 'required';

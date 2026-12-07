/**
 * 주소의 해시(`#<값>`)에서 링크 값을 읽고, 곧바로 주소에서 지운다(Q-207, NFR-28).
 * 값은 호출한 쪽의 메모리에만 두고 저장소·로그에 남기지 않는다. 값이 없으면 빈 문자열.
 */
export function takeLinkTokenFromHash(): string {
  const raw = window.location.hash.replace(/^#/, '');
  if (window.location.hash) {
    window.history.replaceState(
      window.history.state,
      '',
      window.location.pathname + window.location.search,
    );
  }
  try {
    return decodeURIComponent(raw);
  } catch {
    return raw;
  }
}

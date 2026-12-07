// 프론트 로거. 개발 빌드에서만 console에 출력하고 운영 빌드는 출력하지 않는다(OPS-06).
// 토큰·이메일·링크 값·본문을 넘기지 않는다. NODE_ENV는 빌드 시점 값으로 치환된다.
type Fields = Record<string, unknown>;

const enabled = process.env.NODE_ENV !== 'production';

export const logger = {
  debug(message: string, fields?: Fields): void {
    if (enabled) console.debug(message, fields ?? {});
  },
  info(message: string, fields?: Fields): void {
    if (enabled) console.info(message, fields ?? {});
  },
  warn(message: string, fields?: Fields): void {
    if (enabled) console.warn(message, fields ?? {});
  },
  error(message: string, fields?: Fields): void {
    if (enabled) console.error(message, fields ?? {});
  },
};

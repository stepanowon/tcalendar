import { afterEach, describe, expect, it, vi } from 'vitest';

const methods = ['debug', 'info', 'warn', 'error'] as const;

async function loadLogger(nodeEnv: string) {
  vi.resetModules();
  vi.stubEnv('NODE_ENV', nodeEnv);
  return (await import('./logger')).logger;
}

afterEach(() => {
  vi.unstubAllEnvs();
  vi.resetModules();
});

describe('FE-06 logger (Q-272, OPS-06)', () => {
  describe.each(['test', 'development'])('NODE_ENV=%s는 console에 남긴다', (env) => {
    it.each(methods)('%s 호출이 console.%s로 전달된다', async (method) => {
      const spy = vi.spyOn(console, method).mockImplementation(() => undefined);
      const logger = await loadLogger(env);
      logger[method]('메시지', { request_id: 'r1' });
      expect(spy).toHaveBeenCalledTimes(1);
      expect(spy).toHaveBeenCalledWith('메시지', { request_id: 'r1' });
    });

    it('필드를 생략하면 빈 객체를 넘긴다', async () => {
      const spy = vi.spyOn(console, 'info').mockImplementation(() => undefined);
      const logger = await loadLogger(env);
      logger.info('only message');
      expect(spy).toHaveBeenCalledWith('only message', {});
    });
  });

  describe('NODE_ENV=production은 아무것도 남기지 않는다', () => {
    it.each(methods)('%s는 console을 호출하지 않는다', async (method) => {
      const spies = methods.map((m) => vi.spyOn(console, m).mockImplementation(() => undefined));
      const logger = await loadLogger('production');
      logger[method]('메시지', { request_id: 'r1' });
      logger[method]('필드 없음');
      for (const spy of spies) expect(spy).not.toHaveBeenCalled();
    });
  });
});

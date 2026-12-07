import '@testing-library/jest-dom/vitest';
import { cleanup } from '@testing-library/react';
import { afterEach } from 'vitest';

// 시험마다 렌더한 트리를 정리한다(포털로 붙은 대화상자 포함)
afterEach(cleanup);

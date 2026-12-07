// 프론트엔드 린트 설정. 근거: DEP-07~DEP-11, CODE-01, CODE-09, CODE-10, OPS-03, OPS-06 (docs/8-project-principle.md)
// no-restricted-* 규칙은 파일 묶음마다 설정이 통째로 교체되므로, 묶음별 목록을 함수로 조합한다.
import js from '@eslint/js';
import nextPlugin from '@next/eslint-plugin-next';
import reactHooks from 'eslint-plugin-react-hooks';
import globals from 'globals';
import tseslint from 'typescript-eslint';

const SRC = 'src/**/*.{ts,tsx}';

// ---------------------------------------------------------------------------
// 기능 사이 허용 의존(3.2절 표, Q-238). 표에 없는 방향은 금지다.
// ---------------------------------------------------------------------------
const FEATURES = ['auth', 'member', 'category', 'schedule', 'calendar', 'sharing'];
const ALLOWED_FEATURE_DEPS = {
  auth: [],
  member: [],
  category: [],
  schedule: ['category'],
  calendar: ['schedule', 'category'],
  sharing: ['category'],
};

// ---------------------------------------------------------------------------
// 금지 패키지(DEP-10, DEP-11, Q-241). 목록에 없는 새 패키지는 문서 개정과 함께 추가한다.
// ---------------------------------------------------------------------------
const BANNED_PACKAGES = [
  // 시간대 계산·날짜 라이브러리(DEP-11, Q-241). date-fns는 허용, 시간대는 @date-fns/tz만 shared/lib/date에서
  ...[
    'moment',
    'moment-timezone',
    'luxon',
    'dayjs',
    'rrule',
    'date-fns-tz',
    'spacetime',
    'js-joda',
    '@js-joda/core',
  ].map((name) => ({
    name,
    message: '시간대·반복 계산 라이브러리는 쓰지 않는다 (DEP-11, Q-241).',
  })),
  // 전역 상태 라이브러리(DEP-11). 서버 상태는 TanStack Query
  ...[
    'redux',
    '@reduxjs/toolkit',
    'react-redux',
    'zustand',
    'jotai',
    'recoil',
    'mobx',
    'mobx-react',
    'valtio',
    'xstate',
  ].map((name) => ({
    name,
    message: '전역 상태 라이브러리는 쓰지 않는다 (DEP-11). 서버 상태는 TanStack Query.',
  })),
  // 서버 호출은 shared/api 클라이언트로만(DEP-09)
  ...[
    'axios',
    'ky',
    'got',
    'swr',
    'superagent',
    'cross-fetch',
    'isomorphic-fetch',
    'node-fetch',
    'undici',
  ].map((name) => ({
    name,
    message: '서버 호출은 shared/api 클라이언트로만 한다 (DEP-09, DEP-11).',
  })),
  // 브라우저 저장소 래퍼(OPS-03)
  ...['js-cookie', 'universal-cookie', 'localforage', 'idb', 'idb-keyval', 'dexie', 'store2'].map(
    (name) => ({
      name,
      message: '브라우저 저장소에 토큰을 두지 않는다 (OPS-03, DEP-11).',
    }),
  ),
  // Next.js 서버 기능(DEP-10)
  ...['next/headers', 'next/server', 'next/image', 'next/og'].map((name) => ({
    name,
    message: '정적 내보내기에서 쓸 수 없는 Next.js 서버 기능이다 (DEP-10).',
  })),
];

const DATE_TZ = {
  name: '@date-fns/tz',
  message: '@date-fns/tz는 src/shared/lib/date에서만 가져온다 (CODE-09, Q-241).',
};

const group = (patterns, message) => ({ group: patterns, message });

const NOT_FEATURE_DEEP = '다른 기능은 공개 진입점 @/features/<기능>으로만 가져온다 (DEP-08).';

// 기능 `name`에 적용하는 계층·경계 패턴
function featurePatterns(name) {
  const allowed = ALLOWED_FEATURE_DEPS[name];
  const patterns = [
    group(['@/app', '@/app/**', '**/app/**'], 'features는 app을 가져오지 않는다 (DEP-07).'),
  ];
  for (const other of FEATURES) {
    if (other === name) continue;
    if (allowed.includes(other)) {
      // 허용된 기능: 공개 진입점만
      patterns.push(
        group(
          [`@/features/${other}/**`, `../${other}/**`, `../../${other}/**`, `../../../${other}/**`],
          NOT_FEATURE_DEEP,
        ),
      );
    } else {
      patterns.push(
        group(
          [
            `@/features/${other}`,
            `@/features/${other}/**`,
            `../${other}`,
            `../${other}/**`,
            `../../${other}`,
            `../../${other}/**`,
            `../../../${other}`,
            `../../../${other}/**`,
          ],
          `${name} 기능은 ${other} 기능을 가져올 수 없다. 허용 의존은 8-project-principle 3.2절 표뿐이다 (DEP-08, Q-238).`,
        ),
      );
    }
  }
  return patterns;
}

const SHARED_PATTERNS = [
  group(
    ['@/features', '@/features/**', '@/app', '@/app/**', '**/features/**', '**/app/**'],
    'shared는 features·app을 가져오지 않는다 (DEP-07).',
  ),
];

const APP_PATTERNS = [
  group(
    ['@/features/*/**'],
    'app은 기능의 공개 진입점(@/features/<기능>)만 가져온다 (DEP-07, DEP-08).',
  ),
  group(
    ['@/shared/api/**'],
    'app은 shared/api 내부 파일을 직접 가져오지 않는다. 라우트 파일은 데이터를 다루지 않는다 (DEP-07, DEP-09).',
  ),
];

// page.tsx는 shared/api 진입점도 가져오지 않는다. 세션 Context 배치는 layout.tsx만(아키텍처 6.6절)
const PAGE_PATTERNS = [
  group(
    ['@/shared/api'],
    'page.tsx는 데이터·세션을 직접 다루지 않는다. 기능 컴포넌트를 배치만 한다 (DEP-07).',
  ),
];

const restrictedImports = (patterns, { dateTz = true } = {}) => [
  'error',
  {
    paths: dateTz ? [...BANNED_PACKAGES, DATE_TZ] : BANNED_PACKAGES,
    patterns,
  },
];

// ---------------------------------------------------------------------------
// no-restricted-syntax 조각
// ---------------------------------------------------------------------------
const COLOR_RE = '(?:#(?:[0-9a-fA-F]{8}|[0-9a-fA-F]{6}|[0-9a-fA-F]{3,4})\\b|\\b(?:rgba?|hsla?)\\()';

const SYNTAX_USE_SERVER = {
  selector: 'ExpressionStatement[directive="use server"]',
  message: 'Server Action("use server")은 쓰지 않는다 (DEP-10).',
};
const SYNTAX_COLOR = [
  {
    selector: `Literal[value=/${COLOR_RE}/]`,
    message:
      '색 값(HEX·rgb()·hsl())은 src/shared/ui/tokens 밖에서 쓰지 않는다. 의미 토큰을 쓴다 (CODE-10, Q-299).',
  },
  {
    selector: `TemplateElement[value.raw=/${COLOR_RE}/]`,
    message:
      '색 값(HEX·rgb()·hsl())은 src/shared/ui/tokens 밖에서 쓰지 않는다. 의미 토큰을 쓴다 (CODE-10, Q-299).',
  },
];
// window.localStorage 같은 우회 접근
const SYNTAX_STORAGE = {
  selector:
    'MemberExpression[object.name=/^(window|globalThis|self)$/][property.name=/^(localStorage|sessionStorage|indexedDB)$/]',
  message: '브라우저 저장소(localStorage·sessionStorage·indexedDB)는 쓰지 않는다 (OPS-03).',
};
const SYNTAX_FETCH = {
  selector: 'MemberExpression[object.name=/^(window|globalThis|self)$/][property.name="fetch"]',
  message: 'fetch는 src/shared/api 밖에서 직접 쓰지 않는다 (DEP-09).',
};

const restrictedSyntax = ({ color = true, fetch = true } = {}) => [
  'error',
  SYNTAX_USE_SERVER,
  SYNTAX_STORAGE,
  ...(fetch ? [SYNTAX_FETCH] : []),
  ...(color ? SYNTAX_COLOR : []),
];

const GLOBAL_STORAGE = ['localStorage', 'sessionStorage', 'indexedDB'].map((name) => ({
  name,
  message: '브라우저 저장소에 토큰 등을 두지 않는다 (OPS-03).',
}));
const GLOBAL_FETCH = {
  name: 'fetch',
  message: 'fetch는 src/shared/api의 클라이언트로만 호출한다 (DEP-09).',
};
const restrictedGlobals = ({ fetch = true } = {}) => [
  'error',
  ...GLOBAL_STORAGE,
  ...(fetch ? [GLOBAL_FETCH] : []),
];

// ---------------------------------------------------------------------------
// 설정 본체. 뒤에 오는 묶음이 앞 묶음의 같은 규칙을 통째로 교체한다.
// ---------------------------------------------------------------------------
export default tseslint.config(
  {
    ignores: [
      '.next/**',
      'out/**',
      'node_modules/**',
      'coverage/**',
      'playwright-report/**',
      'next-env.d.ts',
      'src/shared/api/generated/**', // OpenAPI 생성 타입(손으로 고치지 않음)
    ],
  },

  js.configs.recommended,

  // 타입 정보 기반 권장 규칙(CODE-01)
  {
    files: ['**/*.{ts,tsx}'],
    extends: [tseslint.configs.recommendedTypeChecked],
    languageOptions: {
      parserOptions: {
        projectService: true,
        tsconfigRootDir: import.meta.dirname,
      },
    },
    rules: {
      '@typescript-eslint/ban-ts-comment': [
        'error',
        {
          'ts-expect-error': 'allow-with-description',
          'ts-ignore': true,
          'ts-nocheck': true,
          minimumDescriptionLength: 5,
        },
      ],
      '@typescript-eslint/no-explicit-any': 'error',
    },
  },

  // 설정 파일(.mjs 등)은 타입 검사 규칙을 쓰지 않는다
  {
    files: ['**/*.{js,mjs,cjs}'],
    extends: [tseslint.configs.disableTypeChecked],
    languageOptions: { globals: globals.node },
  },

  // React·Next.js
  reactHooks.configs.flat.recommended,
  nextPlugin.configs['core-web-vitals'],

  {
    files: [SRC],
    languageOptions: { globals: { ...globals.browser } },
    rules: {
      'no-console': 'error', // 로거만 예외(OPS-06)
      'no-restricted-imports': restrictedImports([]),
      'no-restricted-globals': restrictedGlobals(),
      'no-restricted-syntax': restrictedSyntax(),
    },
  },

  // 계층별 import 경계(DEP-07, DEP-08)
  {
    files: ['src/shared/**/*.{ts,tsx}'],
    rules: { 'no-restricted-imports': restrictedImports(SHARED_PATTERNS) },
  },
  {
    files: ['src/app/**/*.{ts,tsx}'],
    rules: { 'no-restricted-imports': restrictedImports(APP_PATTERNS) },
  },
  {
    files: ['src/app/**/page.tsx'],
    rules: { 'no-restricted-imports': restrictedImports([...APP_PATTERNS, ...PAGE_PATTERNS]) },
  },
  ...FEATURES.map((name) => ({
    files: [`src/features/${name}/**/*.{ts,tsx}`],
    rules: { 'no-restricted-imports': restrictedImports(featurePatterns(name)) },
  })),

  // 예외 위치. 각 묶음은 앞선 계층 규칙을 유지해야 하는 경우에만 다시 지정한다
  // @date-fns/tz: shared/lib/date에서만 허용(CODE-09, Q-241). 이 위치도 shared 계층 경계는 지킨다
  {
    files: ['src/shared/lib/date/**/*.{ts,tsx}'],
    rules: { 'no-restricted-imports': restrictedImports(SHARED_PATTERNS, { dateTz: false }) },
  },
  // fetch: shared/api에서만 허용(DEP-09)
  {
    files: ['src/shared/api/**/*.{ts,tsx}'],
    rules: {
      'no-restricted-globals': restrictedGlobals({ fetch: false }),
      'no-restricted-syntax': restrictedSyntax({ fetch: false }),
    },
  },
  // 색 값: 디자인 토큰에서만 허용(CODE-10, Q-299)
  {
    files: ['src/shared/ui/tokens/**/*.{ts,tsx}'],
    rules: { 'no-restricted-syntax': restrictedSyntax({ color: false }) },
  },
  // console.*: 로거에서만 허용(OPS-06). 로거는 src/shared/lib/logger.ts 또는 logger/ 디렉터리
  {
    files: ['src/shared/lib/logger.{ts,tsx}', 'src/shared/lib/logger/**/*.{ts,tsx}'],
    rules: { 'no-console': 'off' },
  },

  // 시험 코드: 개발 환경에서 직접 호출이 필요할 수 있어 fetch만 푼다(시험 디렉터리는 FE 시험 Task에서 정리)
  {
    files: ['**/*.test.{ts,tsx}', 'tests/**/*.ts'],
    rules: {
      'no-restricted-globals': restrictedGlobals({ fetch: false }),
      'no-restricted-syntax': restrictedSyntax({ fetch: false, color: false }),
    },
  },
);

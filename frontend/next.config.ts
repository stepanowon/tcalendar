import type { NextConfig } from 'next';

// 정적 내보내기(ADR-02, DEP-10). rewrites·redirects·headers는 두지 않는다(OPS-02).
const nextConfig: NextConfig = {
  output: 'export',
  images: { unoptimized: true },
};

export default nextConfig;

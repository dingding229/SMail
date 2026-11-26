import { BRAND_REGISTRY, FREE_EMAIL_DOMAINS, PUBLIC_SUFFIXES, type BrandEntry } from './registry';

export interface BrandIconPair {
  light: string;
  dark?: string;
}

const DOMAIN_INDEX = new Map<string, BrandEntry>();
const SYSTEM_ADDRESS_INDEX = new Map<string, BrandEntry>();

for (const brand of BRAND_REGISTRY) {
  for (const d of brand.domains) {
    DOMAIN_INDEX.set(d.trim().toLowerCase(), brand);
  }
  for (const addr of brand.systemAddresses ?? []) {
    SYSTEM_ADDRESS_INDEX.set(addr.trim().toLowerCase(), brand);
  }
}

/**
 * 根据发件邮箱地址匹配内置品牌：
 * 1. 先精确匹配官方系统通知地址（如 noreply@qq.com、no-reply@accounts.google.com）；
 * 2. 免费个人邮箱域名（gmail.com、qq.com、163.com、outlook.com 等）不算品牌，直接返回 null；
 * 3. 从完整域名逐级向上匹配父域名，绝不匹配到公共后缀（如 com.cn、co.uk）或顶级域。
 */
export function matchBrandByEmail(email: string | undefined | null): BrandEntry | null {
  if (!email) return null;
  const normalized = email.trim().toLowerCase();
  const atIdx = normalized.lastIndexOf('@');
  if (atIdx <= 0 || atIdx === normalized.length - 1) return null;

  const exactSystem = SYSTEM_ADDRESS_INDEX.get(normalized);
  if (exactSystem) return exactSystem;

  const fullDomain = normalized.slice(atIdx + 1).replace(/\.$/, '');
  if (!fullDomain || !fullDomain.includes('.')) return null;

  if (FREE_EMAIL_DOMAINS.has(fullDomain)) {
    return null;
  }

  const labels = fullDomain.split('.');
  for (let i = 0; i <= labels.length - 2; i += 1) {
    const candidate = labels.slice(i).join('.');
    if (PUBLIC_SUFFIXES.has(candidate)) {
      break;
    }
    const hit = DOMAIN_INDEX.get(candidate);
    if (hit) {
      return hit;
    }
  }

  return null;
}

let cachedIconsPromise: Promise<Record<string, BrandIconPair>> | null = null;
let loadedIcons: Record<string, BrandIconPair> | null = null;

/**
 * 按需动态加载生成的品牌图标模块，不阻塞首屏渲染。
 */
export function loadBrandIcons(): Promise<Record<string, BrandIconPair>> {
  if (loadedIcons) {
    return Promise.resolve(loadedIcons);
  }
  if (!cachedIconsPromise) {
    cachedIconsPromise = import('@/generated/brandIcons').then((mod) => {
      loadedIcons = mod.BRAND_ICONS;
      return loadedIcons;
    });
  }
  return cachedIconsPromise;
}

export function getLoadedBrandIcon(brandId: string, isDark: boolean): string | null {
  if (!loadedIcons) return null;
  const pair = loadedIcons[brandId];
  if (!pair) return null;
  return isDark ? (pair.dark ?? pair.light) : pair.light;
}

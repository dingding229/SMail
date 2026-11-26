const ALLOWED_TAGS = new Set([
  'svg',
  'g',
  'path',
  'circle',
  'ellipse',
  'rect',
  'polygon',
  'polyline',
  'line',
  'text',
]);

const ALLOWED_ATTRS = new Set([
  'xmlns',
  'viewbox',
  'width',
  'height',
  'fill',
  'stroke',
  'stroke-width',
  'stroke-linecap',
  'stroke-linejoin',
  'fill-rule',
  'clip-rule',
  'opacity',
  'fill-opacity',
  'stroke-opacity',
  'transform',
  'd',
  'cx',
  'cy',
  'r',
  'rx',
  'ry',
  'x',
  'y',
  'x1',
  'y1',
  'x2',
  'y2',
  'points',
  'text-anchor',
  'dominant-baseline',
  'font-family',
  'font-size',
  'font-weight',
]);

const DANGEROUS_BLOCK_RE =
  /<(script|foreignObject|style|iframe|object|embed|defs|filter|mask|clipPath|linearGradient|radialGradient|pattern|symbol|use|image)\b[^>]*>[\s\S]*?<\/\1>/gi;
const DANGEROUS_SELF_CLOSING_RE =
  /<(script|foreignObject|style|iframe|object|embed|use|image)\b[^>]*\/?>/gi;

/**
 * 构建期 SVG 白名单清洗：
 * - 彻底剥离 script、foreignObject、style、defs、use、image 等危险或外部引用元素；
 * - 仅保留基础几何标签与安全白名单属性；
 * - 剔除所有 on* 事件属性、style、href/xlink:href 以及含 url(/javascript:/data: 的属性值。
 */
export function sanitizeSvg(rawSvg: string, replaceFill?: string): string {
  let cleaned = rawSvg
    .replace(/<\?xml[\s\S]*?\?>/gi, '')
    .replace(/<!DOCTYPE[\s\S]*?>/gi, '')
    .replace(/<!--[\s\S]*?-->/g, '')
    .replace(DANGEROUS_BLOCK_RE, '')
    .replace(DANGEROUS_SELF_CLOSING_RE, '');

  cleaned = cleaned.replace(
    /<(\/?)([a-zA-Z][a-zA-Z0-9:-]*)([^>]*)>/g,
    (_full, closing: string, rawTag: string, rawAttrs: string) => {
      const tag = rawTag.toLowerCase();
      if (!ALLOWED_TAGS.has(tag)) {
        return '';
      }
      if (closing) {
        return `</${tag}>`;
      }

      const selfClosing = /\/\s*$/.test(rawAttrs);
      const attrsBody = selfClosing ? rawAttrs.replace(/\/\s*$/, '') : rawAttrs;
      const safeAttrs: string[] = [];

      const attrRe = /([a-zA-Z_:][a-zA-Z0-9_.:-]*)\s*=\s*(?:"([^"]*)"|'([^']*)')/g;
      let match: RegExpExecArray | null = attrRe.exec(attrsBody);
      let hasXmlns = false;

      while (match !== null) {
        const attrName = match[1] ?? '';
        const lowerName = attrName.toLowerCase();
        const attrVal = (match[2] ?? match[3] ?? '').trim();

        const isUnsafe =
          lowerName.startsWith('on') ||
          lowerName === 'style' ||
          lowerName === 'href' ||
          lowerName.endsWith(':href') ||
          !ALLOWED_ATTRS.has(lowerName) ||
          /url\s*\(|javascript:|data:/i.test(attrVal);

        if (!isUnsafe) {
          let finalVal = attrVal;
          if (replaceFill && lowerName === 'fill' && finalVal.toLowerCase() === 'currentcolor') {
            finalVal = replaceFill;
          }
          if (lowerName === 'xmlns') hasXmlns = true;
          const canonicalName = lowerName === 'viewbox' ? 'viewBox' : lowerName;
          safeAttrs.push(`${canonicalName}="${finalVal.replace(/"/g, '&quot;')}"`);
        }

        match = attrRe.exec(attrsBody);
      }

      if (tag === 'svg') {
        if (!hasXmlns) {
          safeAttrs.unshift('xmlns="http://www.w3.org/2000/svg"');
        }
        if (replaceFill && !safeAttrs.some((a) => a.startsWith('fill='))) {
          safeAttrs.push(`fill="${replaceFill}"`);
        }
      }

      const attrStr = safeAttrs.length > 0 ? ` ${safeAttrs.join(' ')}` : '';
      return `<${tag}${attrStr}${selfClosing ? '/>' : '>'}`;
    },
  );

  return cleaned.replace(/\s+/g, ' ').replace(/>\s+</g, '><').trim();
}

export function svgToDataUri(svg: string): string {
  return `data:image/svg+xml;utf8,${encodeURIComponent(svg)}`;
}

/**
 * 兜底品牌图标：品牌色圆角底 + 白色居中首字母
 */
export function buildMonogramSvg(color: string, initial: string): string {
  const safeColor = /^#[0-9a-fA-F]{3,8}$/.test(color) ? color : '#2563EB';
  const ch = (initial || '?').slice(0, 2).replace(/[<>&"]/g, '');
  const fontSize = ch.length > 1 ? 11 : 14;
  return `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24"><rect width="24" height="24" rx="12" fill="${safeColor}"/><text x="12" y="13" fill="#ffffff" text-anchor="middle" dominant-baseline="central" font-family="sans-serif" font-size="${fontSize}" font-weight="600">${ch}</text></svg>`;
}

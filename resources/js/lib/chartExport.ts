function sanitizeFilename(name: string): string {
  const cleaned = name
    .trim()
    .toLowerCase()
    .replace(/[^a-z0-9_-]+/g, '-')
    .replace(/^-+|-+$/g, '');
  return cleaned || 'ducklens-chart';
}

function getSvgDimensions(svgEl: SVGSVGElement): { width: number; height: number } {
  const vb = svgEl.viewBox?.baseVal;
  if (vb && vb.width > 0 && vb.height > 0) {
    return { width: vb.width, height: vb.height };
  }
  const rect = svgEl.getBoundingClientRect();
  return {
    width: Math.max(Math.round(rect.width), 640),
    height: Math.max(Math.round(rect.height), 320),
  };
}

function serializeStyledSvg(svgEl: SVGSVGElement): { markup: string; width: number; height: number } {
  const { width, height } = getSvgDimensions(svgEl);
  const clone = svgEl.cloneNode(true) as SVGSVGElement;
  const isDark = document.documentElement.classList.contains('dark');
  const bg = isDark ? '#0b1120' : '#ffffff';
  const textColor = isDark ? '#cbd5e1' : '#334155';

  clone.setAttribute('xmlns', 'http://www.w3.org/2000/svg');
  clone.setAttribute('xmlns:xlink', 'http://www.w3.org/1999/xlink');
  clone.setAttribute('width', String(width));
  clone.setAttribute('height', String(height));
  if (!clone.getAttribute('viewBox')) {
    clone.setAttribute('viewBox', `0 0 ${width} ${height}`);
  }

  const styleEl = document.createElementNS('http://www.w3.org/2000/svg', 'style');
  styleEl.textContent = `
    text { font-family: ui-monospace, SFMono-Regular, Menlo, Monaco, Consolas, monospace; fill: ${textColor}; }
    .kpi-value { font-family: system-ui, -apple-system, sans-serif; font-weight: 700; }
  `;
  clone.insertBefore(styleEl, clone.firstChild);

  const bgRect = document.createElementNS('http://www.w3.org/2000/svg', 'rect');
  bgRect.setAttribute('x', '0');
  bgRect.setAttribute('y', '0');
  bgRect.setAttribute('width', String(width));
  bgRect.setAttribute('height', String(height));
  bgRect.setAttribute('rx', '12');
  bgRect.setAttribute('fill', bg);
  clone.insertBefore(bgRect, styleEl.nextSibling);

  const markup = new XMLSerializer().serializeToString(clone);
  return { markup, width, height };
}

function triggerDownload(blob: Blob, filename: string): void {
  const url = URL.createObjectURL(blob);
  const a = document.createElement('a');
  a.href = url;
  a.download = filename;
  document.body.appendChild(a);
  a.click();
  document.body.removeChild(a);
  setTimeout(() => URL.revokeObjectURL(url), 1000);
}

export function exportSvgElementAsSvg(svgEl: SVGSVGElement | null, filenameBase: string): void {
  if (!svgEl) return;
  const { markup } = serializeStyledSvg(svgEl);
  const blob = new Blob([markup], { type: 'image/svg+xml;charset=utf-8' });
  triggerDownload(blob, `${sanitizeFilename(filenameBase)}.svg`);
}

export function exportSvgElementAsPng(
  svgEl: SVGSVGElement | null,
  filenameBase: string,
  scale = 2,
): Promise<void> {
  return new Promise((resolve, reject) => {
    if (!svgEl) {
      resolve();
      return;
    }
    const { markup, width, height } = serializeStyledSvg(svgEl);
    const svgBlob = new Blob([markup], { type: 'image/svg+xml;charset=utf-8' });
    const url = URL.createObjectURL(svgBlob);

    const img = new Image();
    img.onload = () => {
      try {
        const canvas = document.createElement('canvas');
        canvas.width = Math.round(width * scale);
        canvas.height = Math.round(height * scale);
        const ctx = canvas.getContext('2d');
        if (!ctx) {
          URL.revokeObjectURL(url);
          reject(new Error('Canvas 2D context is unavailable.'));
          return;
        }
        ctx.scale(scale, scale);
        ctx.drawImage(img, 0, 0, width, height);
        URL.revokeObjectURL(url);

        canvas.toBlob((pngBlob) => {
          if (pngBlob) {
            triggerDownload(pngBlob, `${sanitizeFilename(filenameBase)}.png`);
          }
          resolve();
        }, 'image/png');
      } catch (err) {
        URL.revokeObjectURL(url);
        reject(err);
      }
    };
    img.onerror = () => {
      URL.revokeObjectURL(url);
      reject(new Error('Could not rasterize SVG to PNG.'));
    };
    img.src = url;
  });
}

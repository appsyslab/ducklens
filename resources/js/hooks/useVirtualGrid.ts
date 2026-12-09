import { useCallback, useEffect, useMemo, useRef, useState, type RefObject } from 'react';

export interface UseVirtualGridOptions {
  rowCount: number;
  columnWidths: number[];
  rowHeight: number;
  pinnedLeftWidth?: number;
  overscanRows?: number;
  overscanCols?: number;
}

export interface VirtualRowItem {
  index: number;
  top: number;
}

export interface VirtualColItem {
  index: number;
  left: number;
  width: number;
}

export interface VirtualGridState {
  containerRef: RefObject<HTMLDivElement | null>;
  onScroll: () => void;
  viewportWidth: number;
  viewportHeight: number;
  scrollTop: number;
  scrollLeft: number;
  totalHeight: number;
  totalDataWidth: number;
  totalWidth: number;
  columnOffsets: number[];
  rowRange: { start: number; end: number };
  colRange: { start: number; end: number };
  visibleRows: VirtualRowItem[];
  visibleCols: VirtualColItem[];
  scrollToTop: () => void;
}

const FALLBACK_VIEWPORT_WIDTH = 960;
const FALLBACK_VIEWPORT_HEIGHT = 480;

function findStartColumn(offsets: number[], widths: number[], scrollLeft: number): number {
  let lo = 0;
  let hi = offsets.length - 1;
  let ans = offsets.length;
  while (lo <= hi) {
    const mid = (lo + hi) >>> 1;
    if (offsets[mid] + widths[mid] > scrollLeft) {
      ans = mid;
      hi = mid - 1;
    } else {
      lo = mid + 1;
    }
  }
  return ans;
}

export function useVirtualGrid({
  rowCount,
  columnWidths,
  rowHeight,
  pinnedLeftWidth = 0,
  overscanRows = 12,
  overscanCols = 3,
}: UseVirtualGridOptions): VirtualGridState {
  const containerRef = useRef<HTMLDivElement | null>(null);
  const rafIdRef = useRef<number | null>(null);
  const latestScrollRef = useRef({ top: 0, left: 0 });

  const [viewport, setViewport] = useState({ width: 0, height: 0 });
  const [scroll, setScroll] = useState({ top: 0, left: 0 });

  useEffect(() => {
    const el = containerRef.current;
    if (!el) return;

    const measure = () => {
      const nextWidth = el.clientWidth;
      const nextHeight = el.clientHeight;
      setViewport((prev) =>
        prev.width === nextWidth && prev.height === nextHeight
          ? prev
          : { width: nextWidth, height: nextHeight },
      );
    };

    measure();

    if (typeof ResizeObserver === 'undefined') {
      window.addEventListener('resize', measure);
      return () => window.removeEventListener('resize', measure);
    }

    const observer = new ResizeObserver(() => {
      measure();
    });
    observer.observe(el);
    return () => observer.disconnect();
  }, []);

  useEffect(() => {
    return () => {
      if (rafIdRef.current !== null) {
        cancelAnimationFrame(rafIdRef.current);
      }
    };
  }, []);

  const onScroll = useCallback(() => {
    const el = containerRef.current;
    if (!el) return;
    latestScrollRef.current = { top: el.scrollTop, left: el.scrollLeft };

    if (rafIdRef.current !== null) return;
    rafIdRef.current = requestAnimationFrame(() => {
      rafIdRef.current = null;
      const next = latestScrollRef.current;
      setScroll((prev) =>
        prev.top === next.top && prev.left === next.left ? prev : { top: next.top, left: next.left },
      );
    });
  }, []);

  const scrollToTop = useCallback(() => {
    const el = containerRef.current;
    if (el) {
      el.scrollTop = 0;
    }
    latestScrollRef.current = { top: 0, left: latestScrollRef.current.left };
    setScroll((prev) => (prev.top === 0 ? prev : { top: 0, left: prev.left }));
  }, []);

  const { columnOffsets, totalDataWidth } = useMemo(() => {
    const offsets = new Array<number>(columnWidths.length);
    let acc = 0;
    for (let i = 0; i < columnWidths.length; i++) {
      offsets[i] = acc;
      acc += columnWidths[i];
    }
    return { columnOffsets: offsets, totalDataWidth: acc };
  }, [columnWidths]);

  const totalHeight = rowCount * rowHeight;
  const totalWidth = pinnedLeftWidth + totalDataWidth;

  const effectiveHeight = viewport.height > 0 ? viewport.height : FALLBACK_VIEWPORT_HEIGHT;
  const effectiveWidth = viewport.width > 0 ? viewport.width : FALLBACK_VIEWPORT_WIDTH;

  const rowRange = useMemo(() => {
    if (rowCount === 0 || rowHeight <= 0) {
      return { start: 0, end: 0 };
    }
    const maxScrollTop = Math.max(0, totalHeight - effectiveHeight);
    const clampedTop = Math.min(scroll.top, maxScrollTop);
    const firstVisible = Math.floor(clampedTop / rowHeight);
    const lastVisible = Math.ceil((clampedTop + effectiveHeight) / rowHeight);
    const start = Math.max(0, firstVisible - overscanRows);
    const end = Math.min(rowCount, lastVisible + overscanRows);
    return { start, end };
  }, [rowCount, rowHeight, totalHeight, effectiveHeight, scroll.top, overscanRows]);

  const colRange = useMemo(() => {
    const colCount = columnWidths.length;
    if (colCount === 0) {
      return { start: 0, end: 0 };
    }
    const dataViewportWidth = Math.max(1, effectiveWidth - pinnedLeftWidth);
    const firstVisible = findStartColumn(columnOffsets, columnWidths, scroll.left);
    const rightEdge = scroll.left + dataViewportWidth;

    let lastVisible = firstVisible;
    while (lastVisible < colCount && columnOffsets[lastVisible] < rightEdge) {
      lastVisible++;
    }

    const start = Math.max(0, firstVisible - overscanCols);
    const end = Math.min(colCount, lastVisible + overscanCols);
    return { start, end };
  }, [columnOffsets, columnWidths, effectiveWidth, pinnedLeftWidth, scroll.left, overscanCols]);

  const visibleRows = useMemo(() => {
    const items: VirtualRowItem[] = [];
    for (let i = rowRange.start; i < rowRange.end; i++) {
      items.push({ index: i, top: i * rowHeight });
    }
    return items;
  }, [rowRange.start, rowRange.end, rowHeight]);

  const visibleCols = useMemo(() => {
    const items: VirtualColItem[] = [];
    for (let i = colRange.start; i < colRange.end; i++) {
      items.push({ index: i, left: columnOffsets[i], width: columnWidths[i] });
    }
    return items;
  }, [colRange.start, colRange.end, columnOffsets, columnWidths]);

  return {
    containerRef,
    onScroll,
    viewportWidth: viewport.width,
    viewportHeight: viewport.height,
    scrollTop: scroll.top,
    scrollLeft: scroll.left,
    totalHeight,
    totalDataWidth,
    totalWidth,
    columnOffsets,
    rowRange,
    colRange,
    visibleRows,
    visibleCols,
    scrollToTop,
  };
}

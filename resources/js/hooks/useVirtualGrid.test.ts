import { act, renderHook } from '@testing-library/react';
import { describe, expect, it } from 'vitest';
import { useVirtualGrid } from './useVirtualGrid';

describe('useVirtualGrid', () => {
  it('computes column offsets, total dimensions, and visible ranges for fallback viewport', () => {
    const { result } = renderHook(() =>
      useVirtualGrid({
        rowCount: 1000,
        columnWidths: [100, 200, 150, 250],
        rowHeight: 34,
        pinnedLeftWidth: 64,
        overscanRows: 5,
        overscanCols: 1,
      }),
    );

    expect(result.current.columnOffsets).toEqual([0, 100, 300, 450]);
    expect(result.current.totalDataWidth).toBe(700);
    expect(result.current.totalWidth).toBe(764);
    expect(result.current.totalHeight).toBe(34000);
    expect(result.current.rowRange.start).toBe(0);
    expect(result.current.rowRange.end).toBeGreaterThan(0);
    expect(result.current.visibleRows[0]).toEqual({ index: 0, top: 0 });
    expect(result.current.visibleCols[0]).toEqual({ index: 0, left: 0, width: 100 });
  });

  it('handles zero rows and zero columns gracefully', () => {
    const { result } = renderHook(() =>
      useVirtualGrid({
        rowCount: 0,
        columnWidths: [],
        rowHeight: 34,
      }),
    );

    expect(result.current.rowRange).toEqual({ start: 0, end: 0 });
    expect(result.current.colRange).toEqual({ start: 0, end: 0 });
    expect(result.current.visibleRows).toEqual([]);
    expect(result.current.visibleCols).toEqual([]);
  });

  it('scrollToTop resets scroll position to 0', () => {
    const { result } = renderHook(() =>
      useVirtualGrid({
        rowCount: 200,
        columnWidths: [120, 120],
        rowHeight: 30,
      }),
    );

    const mockEl = document.createElement('div');
    mockEl.scrollTop = 300;
    (result.current.containerRef as { current: HTMLDivElement | null }).current = mockEl;

    act(() => {
      result.current.scrollToTop();
    });

    expect(mockEl.scrollTop).toBe(0);
    expect(result.current.scrollTop).toBe(0);
  });
});

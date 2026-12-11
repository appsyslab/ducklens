# Data Grid Benchmark (Plain HTML `<table>` vs. 2D Virtualized Grid)

Reproducible zero-dependency benchmark comparing a plain HTML `<table>` against DuckLens's 2D virtualized grid (`useVirtualGrid` windowing + fast comparator) across `1,000`, `10,000`, `50,000`, and `100,000` rows × `20` columns.

## Prerequisites
- **Node.js 22+** (uses built-in `fetch` and `WebSocket`, zero `npm install` needed)
- **Google Chrome** or **Chromium**

## Run

```bash
node benchmarks/grid/run_benchmark.mjs
```

To point at a custom Chrome/Chromium binary:

```bash
CHROME_BIN=/usr/bin/chromium node benchmarks/grid/run_benchmark.mjs
```

You can also open `benchmarks/grid/grid_benchmark.html` directly in Chrome (launch with `--enable-precise-memory-info` for V8 heap deltas).

## Metrics Reported
- **`domNodes`**: Total DOM nodes mounted inside the `1200×600` grid viewport.
- **`jsTimeMs`**: Synchronous JS CPU time to build and attach DOM elements.
- **`renderAndPaintMs`**: Total elapsed time including browser layout and paint (measured across a double-`requestAnimationFrame` barrier; `~33ms` = 2-frame floor at 60 FPS).
- **`heapDeltaMB`**: V8 JS heap delta (`performance.memory.usedJSHeapSize`, excluding Blink's C++ DOM/layout tree memory).
- **`avgScrollFrameMs`**: Average latency across 10 programmatic scroll jumps (2-rAF barrier).
- **`sort.oldSortMs` vs `sort.newSortMs`**: Sorting a nullable string column with `localeCompare(..., { numeric: true })` vs. a direct lexicographical comparator.

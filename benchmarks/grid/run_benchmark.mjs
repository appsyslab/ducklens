#!/usr/bin/env node
/**
 * Reproducible headless Chrome benchmark comparing a plain HTML <table>
 * against DuckLens's 2D virtualized grid windowing math and fast comparator.
 *
 * Requirements: Node.js >= 22 (built-in fetch + WebSocket) and Chrome/Chromium.
 * Usage:
 *   node benchmarks/grid/run_benchmark.mjs
 *   CHROME_BIN=/path/to/chrome node benchmarks/grid/run_benchmark.mjs
 */

import { spawn } from 'node:child_process';
import { existsSync, mkdtempSync, rmSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join, resolve } from 'node:path';
import { pathToFileURL } from 'node:url';
import { setTimeout as delay } from 'node:timers/promises';

function findChrome() {
  if (process.env.CHROME_BIN) return process.env.CHROME_BIN;
  const candidates =
    process.platform === 'darwin'
      ? [
          '/Applications/Google Chrome.app/Contents/MacOS/Google Chrome',
          '/Applications/Chromium.app/Contents/MacOS/Chromium',
        ]
      : process.platform === 'win32'
        ? [
            'C:\\Program Files\\Google\\Chrome\\Application\\chrome.exe',
            'C:\\Program Files (x86)\\Google\\Chrome\\Application\\chrome.exe',
          ]
        : ['/usr/bin/google-chrome', '/usr/bin/chromium', '/usr/bin/chromium-browser'];

  for (const bin of candidates) {
    if (existsSync(bin)) return bin;
  }
  throw new Error('Chrome/Chromium not found. Set CHROME_BIN=/path/to/chrome and retry.');
}

const chromeBin = findChrome();
const htmlPath = resolve(import.meta.dirname, 'grid_benchmark.html');
const benchmarkUrl = pathToFileURL(htmlPath).href;
const port = Number(process.env.BENCH_CDP_PORT || 9333);
const profileDir = mkdtempSync(join(tmpdir(), 'ducklens-grid-bench-'));

const chrome = spawn(
  chromeBin,
  [
    '--headless=new',
    '--disable-gpu',
    '--no-first-run',
    '--no-default-browser-check',
    '--enable-precise-memory-info',
    `--remote-debugging-port=${port}`,
    `--user-data-dir=${profileDir}`,
    'about:blank',
  ],
  { stdio: ['ignore', 'pipe', 'pipe'] },
);

async function getWsUrl() {
  for (let i = 0; i < 40; i++) {
    try {
      const res = await fetch(`http://127.0.0.1:${port}/json/list`);
      const pages = await res.json();
      const page = pages.find((p) => p.type === 'page' && p.webSocketDebuggerUrl);
      if (page) return page.webSocketDebuggerUrl;
    } catch {
      // Wait for Chrome DevTools server to start.
    }
    await delay(150);
  }
  throw new Error('Timed out waiting for Chrome DevTools endpoint.');
}

try {
  const wsUrl = await getWsUrl();
  const ws = new WebSocket(wsUrl);
  await new Promise((resolveOpen, rejectOpen) => {
    ws.addEventListener('open', resolveOpen, { once: true });
    ws.addEventListener('error', rejectOpen, { once: true });
  });

  let nextId = 1;
  const pending = new Map();
  ws.addEventListener('message', (ev) => {
    const msg = JSON.parse(ev.data);
    if (msg.id && pending.has(msg.id)) {
      const { resolve: res, reject: rej } = pending.get(msg.id);
      pending.delete(msg.id);
      if (msg.error) rej(new Error(msg.error.message));
      else res(msg.result);
    }
  });

  function send(method, params = {}) {
    const id = nextId++;
    ws.send(JSON.stringify({ id, method, params }));
    return new Promise((res, rej) => pending.set(id, { resolve: res, reject: rej }));
  }

  await send('Page.enable');
  await send('Runtime.enable');
  await send('Page.navigate', { url: benchmarkUrl });

  for (let i = 0; i < 240; i++) {
    const { result } = await send('Runtime.evaluate', {
      expression: 'document.title',
      returnByValue: true,
    });
    if (result.value === 'DONE') break;
    await delay(250);
  }

  const { result } = await send('Runtime.evaluate', {
    expression: 'document.getElementById("results").textContent',
    returnByValue: true,
  });
  console.log(result.value);
  ws.close();
} finally {
  chrome.kill('SIGTERM');
  rmSync(profileDir, { recursive: true, force: true });
}

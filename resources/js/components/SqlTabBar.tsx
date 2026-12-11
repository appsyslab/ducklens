import { Check, Pencil, Plus, X } from 'lucide-react';
import { useEffect, useRef, useState } from 'react';
import type { SqlTab } from '../types';

interface SqlTabBarProps {
  tabs: SqlTab[];
  activeTabId: string;
  onSelect: (tabId: string) => void;
  onCreate: () => void;
  onRename: (tabId: string, title: string) => void;
  onClose: (tabId: string) => void;
}

export function sqlTabsStorageKey(workspaceId: number): string {
  return `ducklens:sql-tabs:ws:${workspaceId}`;
}

export function createDefaultSqlTab(index = 1, initialSQL = ''): SqlTab {
  return {
    id: `tab_${Date.now()}_${Math.random().toString(36).slice(2, 7)}`,
    title: `Query ${index}`,
    sql: initialSQL,
    updatedAt: Date.now(),
  };
}

export function loadWorkspaceSqlTabs(workspaceId: number): { tabs: SqlTab[]; activeTabId: string } {
  try {
    const raw = localStorage.getItem(sqlTabsStorageKey(workspaceId));
    if (raw) {
      const parsed = JSON.parse(raw) as { tabs?: SqlTab[]; activeTabId?: string };
      if (Array.isArray(parsed.tabs) && parsed.tabs.length > 0) {
        const validTabs = parsed.tabs
          .filter((t) => t && typeof t.id === 'string' && typeof t.sql === 'string')
          .map((t, idx) => ({
            id: t.id,
            title: typeof t.title === 'string' && t.title.trim() ? t.title.trim() : `Query ${idx + 1}`,
            sql: t.sql,
            updatedAt: typeof t.updatedAt === 'number' ? t.updatedAt : Date.now(),
          }));
        if (validTabs.length > 0) {
          const activeExists = validTabs.some((t) => t.id === parsed.activeTabId);
          return {
            tabs: validTabs,
            activeTabId: activeExists && parsed.activeTabId ? parsed.activeTabId : validTabs[0].id,
          };
        }
      }
    }
  } catch {
    // Ignore storage read errors and fall back to a default tab.
  }
  const initial = createDefaultSqlTab(1);
  return { tabs: [initial], activeTabId: initial.id };
}

export function saveWorkspaceSqlTabs(workspaceId: number, tabs: SqlTab[], activeTabId: string): void {
  try {
    localStorage.setItem(
      sqlTabsStorageKey(workspaceId),
      JSON.stringify({ tabs, activeTabId }),
    );
  } catch {
    // Ignore quota or storage write errors.
  }
}

export default function SqlTabBar({
  tabs,
  activeTabId,
  onSelect,
  onCreate,
  onRename,
  onClose,
}: SqlTabBarProps) {
  const [editingId, setEditingId] = useState<string | null>(null);
  const [draftTitle, setDraftTitle] = useState('');
  const inputRef = useRef<HTMLInputElement | null>(null);

  useEffect(() => {
    if (editingId && inputRef.current) {
      inputRef.current.focus();
      inputRef.current.select();
    }
  }, [editingId]);

  function startRename(tab: SqlTab) {
    setEditingId(tab.id);
    setDraftTitle(tab.title);
  }

  function commitRename() {
    if (!editingId) return;
    const cleaned = draftTitle.trim();
    if (cleaned) {
      onRename(editingId, cleaned);
    }
    setEditingId(null);
  }

  function cancelRename() {
    setEditingId(null);
    setDraftTitle('');
  }

  return (
    <div
      className="flex items-center gap-1 overflow-x-auto border-b border-slate-200/80 dark:border-white/[0.08] bg-slate-100/70 dark:bg-black/25 px-2 pt-1.5"
      role="tablist"
      aria-label="SQL scratchpad tabs"
    >
      {tabs.map((tab) => {
        const isActive = tab.id === activeTabId;
        const isEditing = editingId === tab.id;

        return (
          <div
            key={tab.id}
            role="tab"
            aria-selected={isActive}
            onClick={() => {
              if (!isEditing) onSelect(tab.id);
            }}
            onDoubleClick={() => startRename(tab)}
            title="Double-click to rename tab"
            className={`group flex items-center gap-1.5 rounded-t-lg border-x border-t px-2.5 py-1 text-[11px] font-medium transition select-none shrink-0 cursor-pointer ${
              isActive
                ? 'border-slate-200/90 dark:border-white/15 bg-white dark:bg-[#0d1424] text-slate-900 dark:text-cyan-300 -mb-px pb-[5px]'
                : 'border-transparent bg-transparent text-slate-500 dark:text-slate-400 hover:bg-white/60 dark:hover:bg-white/[0.04] hover:text-slate-800 dark:hover:text-slate-200'
            }`}
          >
            {isEditing ? (
              <div
                className="flex items-center gap-1"
                onClick={(e) => e.stopPropagation()}
              >
                <input
                  ref={inputRef}
                  type="text"
                  value={draftTitle}
                  onChange={(e) => setDraftTitle(e.target.value)}
                  onBlur={commitRename}
                  onKeyDown={(e) => {
                    if (e.key === 'Enter') commitRename();
                    if (e.key === 'Escape') cancelRename();
                  }}
                  aria-label="Tab name"
                  className="w-28 rounded border border-cyan-400/70 bg-white dark:bg-black/60 px-1.5 py-0.5 font-mono text-[11px] text-slate-900 dark:text-white focus:outline-none"
                />
                <button
                  type="button"
                  onMouseDown={(e) => {
                    e.preventDefault();
                    commitRename();
                  }}
                  title="Save tab name"
                  className="rounded p-0.5 text-emerald-600 dark:text-emerald-400 hover:bg-emerald-500/15 cursor-pointer"
                >
                  <Check className="h-3 w-3" />
                </button>
              </div>
            ) : (
              <>
                <span className="max-w-[140px] truncate font-mono">{tab.title}</span>
                {isActive && (
                  <button
                    type="button"
                    onClick={(e) => {
                      e.stopPropagation();
                      startRename(tab);
                    }}
                    title="Rename tab"
                    aria-label={`Rename ${tab.title}`}
                    className="rounded p-0.5 text-slate-400 opacity-0 group-hover:opacity-100 hover:bg-slate-200/70 dark:hover:bg-white/10 hover:text-slate-700 dark:hover:text-slate-200 transition cursor-pointer"
                  >
                    <Pencil className="h-2.5 w-2.5" />
                  </button>
                )}
                {tabs.length > 1 && (
                  <button
                    type="button"
                    onClick={(e) => {
                      e.stopPropagation();
                      onClose(tab.id);
                    }}
                    title="Close tab"
                    aria-label={`Close ${tab.title}`}
                    className="rounded p-0.5 text-slate-400 hover:bg-rose-500/15 hover:text-rose-500 dark:hover:text-rose-400 transition cursor-pointer"
                  >
                    <X className="h-3 w-3" />
                  </button>
                )}
              </>
            )}
          </div>
        );
      })}

      <button
        type="button"
        onClick={onCreate}
        title="New SQL tab"
        aria-label="New SQL tab"
        className="mb-1 ml-0.5 inline-flex items-center justify-center rounded-md border border-transparent p-1 text-slate-500 dark:text-slate-400 hover:border-slate-300 dark:hover:border-white/15 hover:bg-white/70 dark:hover:bg-white/[0.06] hover:text-cyan-600 dark:hover:text-cyan-300 transition shrink-0 cursor-pointer"
      >
        <Plus className="h-3.5 w-3.5" />
      </button>
    </div>
  );
}

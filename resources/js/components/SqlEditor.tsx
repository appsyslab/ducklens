import { autocompletion } from '@codemirror/autocomplete';
import { defaultKeymap, history, historyKeymap } from '@codemirror/commands';
import { sql as sqlLang } from '@codemirror/lang-sql';
import { Compartment, EditorState } from '@codemirror/state';
import { oneDark } from '@codemirror/theme-one-dark';
import { EditorView, keymap, placeholder as cmPlaceholder } from '@codemirror/view';
import { memo, useEffect, useRef } from 'react';
import { formatDuckSQL } from '../lib/formatSql';

interface SqlEditorProps {
  value: string;
  onChange: (next: string) => void;
  onRun: (sqlToRun: string) => void;
  onSelectionChange?: (selected: string) => void;
  schema: Record<string, string[]>;
  dark: boolean;
  placeholder?: string;
}

const baseTheme = EditorView.theme({
  '&': {
    height: '100%',
    fontSize: '12.5px',
    backgroundColor: 'transparent',
  },
  '.cm-scroller': {
    fontFamily: "'JetBrains Mono', ui-monospace, SFMono-Regular, Menlo, monospace",
    lineHeight: '1.6',
    padding: '10px 6px',
    overflow: 'auto',
  },
  '.cm-gutters': {
    backgroundColor: 'transparent',
    borderRight: '1px solid rgba(148, 163, 184, 0.14)',
    color: 'rgba(148, 163, 184, 0.45)',
  },
  '.cm-activeLine': {
    backgroundColor: 'rgba(34, 211, 238, 0.06)',
  },
  '.cm-activeLineGutter': {
    backgroundColor: 'rgba(34, 211, 238, 0.08)',
  },
  '&.cm-focused': {
    outline: 'none',
  },
});

function SqlEditor({
  value,
  onChange,
  onRun,
  onSelectionChange,
  schema,
  dark,
  placeholder,
}: SqlEditorProps) {
  const containerRef = useRef<HTMLDivElement | null>(null);
  const viewRef = useRef<EditorView | null>(null);
  const themeComp = useRef(new Compartment());
  const langComp = useRef(new Compartment());

  const onChangeRef = useRef(onChange);
  const onRunRef = useRef(onRun);
  const onSelRef = useRef(onSelectionChange);
  onChangeRef.current = onChange;
  onRunRef.current = onRun;
  onSelRef.current = onSelectionChange;

  useEffect(() => {
    if (!containerRef.current) return;

    const runKeymap = keymap.of([
      {
        key: 'Mod-Enter',
        run: (view) => {
          const sel = view.state.selection.main;
          const selected = sel.empty
            ? view.state.doc.toString()
            : view.state.sliceDoc(sel.from, sel.to);
          onRunRef.current(selected);
          return true;
        },
      },
      {
        key: 'Mod-Shift-f',
        run: (view) => {
          const formatted = formatDuckSQL(view.state.doc.toString());
          view.dispatch({
            changes: { from: 0, to: view.state.doc.length, insert: formatted },
          });
          return true;
        },
      },
    ]);

    const state = EditorState.create({
      doc: value,
      extensions: [
        runKeymap,
        history(),
        keymap.of([...defaultKeymap, ...historyKeymap]),
        autocompletion(),
        langComp.current.of(sqlLang({ schema, upperCaseKeywords: true })),
        themeComp.current.of(dark ? oneDark : []),
        baseTheme,
        cmPlaceholder(placeholder ?? 'Write DuckDB SQL here (⌘/Ctrl + Enter to run)...'),
        EditorView.lineWrapping,
        EditorView.updateListener.of((update) => {
          if (update.docChanged) {
            onChangeRef.current(update.state.doc.toString());
          }
          if (update.selectionSet && onSelRef.current) {
            const sel = update.state.selection.main;
            onSelRef.current(
              sel.empty ? '' : update.state.sliceDoc(sel.from, sel.to).trim(),
            );
          }
        }),
      ],
    });

    const view = new EditorView({ state, parent: containerRef.current });
    viewRef.current = view;

    return () => {
      view.destroy();
      viewRef.current = null;
    };
  }, []);

  useEffect(() => {
    const view = viewRef.current;
    if (!view) return;
    const current = view.state.doc.toString();
    if (current !== value) {
      view.dispatch({
        changes: { from: 0, to: current.length, insert: value },
      });
    }
  }, [value]);

  useEffect(() => {
    const view = viewRef.current;
    if (!view) return;
    view.dispatch({
      effects: themeComp.current.reconfigure(dark ? oneDark : []),
    });
  }, [dark]);

  useEffect(() => {
    const view = viewRef.current;
    if (!view) return;
    view.dispatch({
      effects: langComp.current.reconfigure(sqlLang({ schema, upperCaseKeywords: true })),
    });
  }, [schema]);

  return <div ref={containerRef} className="h-full w-full overflow-hidden" />;
}

export default memo(SqlEditor);

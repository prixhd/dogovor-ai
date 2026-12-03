"use client";

import CodeMirror, { EditorView, type ReactCodeMirrorRef } from "@uiw/react-codemirror";
import { yaml } from "@codemirror/lang-yaml";
import { forwardRef, useEffect, useImperativeHandle, useRef, useState } from "react";

export type SourceEditorHandle = {
  insert: (snippet: string, onNewLine?: boolean) => void;
  insertAfterLine: (line: number, text: string) => void;
  cursorLine: () => number;
  lineText: (line: number) => string;
  /** Replaces the line; `select` is a [from, to) column range to select afterwards. */
  replaceLine: (line: number, text: string, select?: [number, number]) => void;
  gotoLine: (line: number) => void;
};

type Props = { value: string; onChange: (v: string) => void; readOnly?: boolean };

/** YAML editor with line numbers; the parent inserts snippets and jumps to lines. */
export const SourceEditor = forwardRef<SourceEditorHandle, Props>(function SourceEditor({ value, onChange, readOnly }, ref) {
  const cm = useRef<ReactCodeMirrorRef>(null);
  const [dark, setDark] = useState(false);
  useEffect(() => setDark(document.documentElement.dataset.theme === "dark"), []);

  useImperativeHandle(ref, () => ({
    insert(snippet, onNewLine) {
      const view = cm.current?.view;
      if (!view) return;
      const sel = view.state.selection.main;
      let from = sel.from;
      let text = snippet;
      if (onNewLine) {
        const line = view.state.doc.lineAt(sel.from);
        from = line.to;
        text = "\n" + snippet;
      }
      view.dispatch({ changes: { from, to: onNewLine ? from : sel.to, insert: text }, selection: { anchor: from + text.length } });
      view.focus();
    },
    insertAfterLine(n, text) {
      const view = cm.current?.view;
      if (!view) return;
      const line = view.state.doc.line(Math.max(1, Math.min(n, view.state.doc.lines)));
      const insert = "\n" + text;
      view.dispatch({ changes: { from: line.to, insert }, selection: { anchor: line.to + insert.length }, effects: EditorView.scrollIntoView(line.to, { y: "center" }) });
      view.focus();
    },
    lineText(n) {
      const view = cm.current?.view;
      if (!view || n < 1 || n > view.state.doc.lines) return "";
      return view.state.doc.line(n).text;
    },
    replaceLine(n, text, select) {
      const view = cm.current?.view;
      if (!view || n < 1 || n > view.state.doc.lines) return;
      const line = view.state.doc.line(n);
      view.dispatch({
        changes: { from: line.from, to: line.to, insert: text },
        selection: select ? { anchor: line.from + select[0], head: line.from + select[1] } : undefined,
      });
      view.focus();
    },
    cursorLine() {
      const view = cm.current?.view;
      return view ? view.state.doc.lineAt(view.state.selection.main.head).number : 1;
    },
    gotoLine(n) {
      const view = cm.current?.view;
      if (!view || n < 1 || n > view.state.doc.lines) return;
      const line = view.state.doc.line(n);
      view.dispatch({ selection: { anchor: line.from, head: line.to }, effects: EditorView.scrollIntoView(line.from, { y: "center" }) });
      view.focus();
    },
  }));

  return (
    <div className="overflow-hidden rounded-xl border border-line text-caption" data-testid="source-editor">
      <CodeMirror
        ref={cm}
        value={value}
        onChange={onChange}
        readOnly={readOnly}
        editable={!readOnly}
        theme={dark ? "dark" : "light"}
        height="560px"
        extensions={[yaml(), EditorView.lineWrapping]}
        basicSetup={{ lineNumbers: true, foldGutter: false, highlightActiveLine: true }}
      />
    </div>
  );
});

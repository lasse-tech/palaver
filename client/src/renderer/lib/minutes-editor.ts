// SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
// SPDX-License-Identifier: AGPL-3.0-or-later

// Minutes editor (#120): CodeMirror 6 on Markdown, formatted or source view (.pv-md classes).

import { defaultKeymap, history, historyKeymap, indentWithTab } from "@codemirror/commands";
import { markdown, markdownKeymap, markdownLanguage } from "@codemirror/lang-markdown";
import { syntaxTree } from "@codemirror/language";
import { Compartment, type Extension, type Range } from "@codemirror/state";
import {
  Decoration,
  type DecorationSet,
  EditorView,
  keymap,
  placeholder,
  ViewPlugin,
  type ViewUpdate,
  WidgetType,
} from "@codemirror/view";

import type { MinutesView } from "../../shared/bridge";
import { formatCommand, linkAt } from "./minutes-format";
import { type FormatCommand, formatKeys } from "./minutes-keys";

/** Markdown marks hidden in the formatted view. */
const hiddenMarks = new Set(["HeaderMark", "EmphasisMark", "CodeMark", "LinkMark", "URL", "LinkTitle", "QuoteMark", "StrikethroughMark"]);

const headingClass: Record<string, string> = {
  ATXHeading1: "pv-md__h1",
  ATXHeading2: "pv-md__h2",
  ATXHeading3: "pv-md__h3",
  ATXHeading4: "pv-md__h3",
  ATXHeading5: "pv-md__h3",
  ATXHeading6: "pv-md__h3",
};

const inlineClass: Record<string, string> = {
  StrongEmphasis: "pv-md__b",
  Emphasis: "pv-md__i",
  InlineCode: "pv-md__code",
  Link: "pv-md__link",
  Strikethrough: "pv-md__del",
};

/** A bullet in place of "-", "*" or "+". */
class BulletWidget extends WidgetType {
  override eq(): boolean {
    return true;
  }
  toDOM(): HTMLElement {
    const span = document.createElement("span");
    span.className = "pv-md__bullet";
    span.textContent = "•";
    return span;
  }
}

/** A checkbox in place of "[ ]" or "[x]"; click toggles the text. */
class TaskWidget extends WidgetType {
  constructor(readonly done: boolean) {
    super();
  }
  override eq(other: TaskWidget): boolean {
    return other.done === this.done;
  }
  toDOM(view: EditorView): HTMLElement {
    const box = document.createElement("input");
    box.type = "checkbox";
    box.className = "pv-md__task";
    box.checked = this.done;
    box.tabIndex = -1;
    box.addEventListener("mousedown", (e) => {
      e.preventDefault();
    });
    box.addEventListener("click", (e) => {
      e.preventDefault();
      const pos = view.posAtDOM(box);
      const text = view.state.sliceDoc(pos, pos + 3);
      if (!/^\[[ xX]\]$/.test(text)) return;
      view.dispatch({ changes: { from: pos + 1, to: pos + 2, insert: this.done ? " " : "x" } });
    });
    return box;
  }
  override ignoreEvent(): boolean {
    return false;
  }
}

/** Decorations for the formatted (live) or source view; hidden: the atomic ranges. */
function decorate(view: EditorView, live: boolean): { all: DecorationSet; hidden: DecorationSet } {
  const { state } = view;
  const lineOf = (pos: number): number => state.doc.lineAt(pos).from;
  const lineEnd = (pos: number): number => state.doc.lineAt(pos).to;
  const lines = new Map<number, string[]>();
  const ranges: Range<Decoration>[] = [];
  const hidden: Range<Decoration>[] = [];
  const line = (pos: number, cls: string): void => {
    const at = lineOf(pos);
    lines.set(at, [...(lines.get(at) ?? []), cls]);
  };
  const mark = (from: number, to: number, cls: string): void => {
    if (from < to) ranges.push(Decoration.mark({ class: cls }).range(from, to));
  };
  const hide = (from: number, to: number, widget?: WidgetType): void => {
    if (from >= to) return;
    const d = Decoration.replace(widget ? { widget } : {}).range(from, to);
    ranges.push(d);
    hidden.push(d);
  };
  for (const { from, to } of view.visibleRanges) {
    syntaxTree(state).iterate({
      from,
      to,
      enter: (node) => {
        const name = node.name;
        // Tables stay raw in the formatted view.
        if (name === "Table" && live) {
          for (let pos = node.from; pos <= node.to; pos = lineEnd(pos) + 1) line(pos, "pv-md__raw");
          return false;
        }
        const heading = headingClass[name];
        if (heading !== undefined) {
          line(node.from, live ? heading : "pv-md__srchead");
          return;
        }
        if (name === "Blockquote" && live) {
          for (let pos = node.from; pos <= node.to; pos = lineEnd(pos) + 1) line(pos, "pv-md__quote");
          return;
        }
        const inline = inlineClass[name];
        if (inline !== undefined) {
          if (live) mark(node.from, node.to, inline);
          return;
        }
        if (name === "TaskMarker") {
          const done = /x/i.test(state.sliceDoc(node.from, node.to));
          if (live) hide(node.from, node.to, new TaskWidget(done));
          else mark(node.from, node.to, "pv-md__mark");
          if (done && live) line(node.from, "pv-md__done");
          return;
        }
        if (name === "ListMark") {
          const bullet = node.node.parent?.parent?.name === "BulletList";
          const task = node.node.nextSibling?.name === "Task";
          if (live && bullet) {
            // "- [ ] ": checkbox only; "- ": bullet.
            hide(node.from, Math.min(node.to + 1, lineEnd(node.from)), task ? undefined : new BulletWidget());
          } else {
            mark(node.from, node.to, live ? "pv-md__num" : "pv-md__mark");
          }
          return;
        }
        if (hiddenMarks.has(name)) {
          if (live) {
            // Hide "# " and "> " with their space.
            const spaced = name === "HeaderMark" || name === "QuoteMark";
            hide(node.from, spaced ? Math.min(node.to + 1, lineEnd(node.from)) : node.to);
          } else {
            mark(node.from, node.to, "pv-md__mark");
          }
        }
      },
    });
  }
  for (const [at, classes] of lines) ranges.push(Decoration.line({ class: classes.join(" ") }).range(at));
  return { all: Decoration.set(ranges, true), hidden: Decoration.set(hidden, true) };
}

function markdownView(live: boolean): Extension {
  const plugin = ViewPlugin.fromClass(
    class {
      decorations: DecorationSet;
      hidden: DecorationSet;
      constructor(view: EditorView) {
        ({ all: this.decorations, hidden: this.hidden } = decorate(view, live));
      }
      update(u: ViewUpdate): void {
        if (u.docChanged || u.viewportChanged || syntaxTree(u.startState) !== syntaxTree(u.state)) {
          ({ all: this.decorations, hidden: this.hidden } = decorate(u.view, live));
        }
      }
    },
    { decorations: (v) => v.decorations },
  );
  return [plugin, EditorView.atomicRanges.of((view) => view.plugin(plugin)?.hidden ?? Decoration.none)];
}

/** Atomic empty lines between blocks in the formatted view, except where a cursor is. */
const gaps = ViewPlugin.fromClass(
  class {
    ranges: DecorationSet;
    constructor(view: EditorView) {
      this.ranges = gapRanges(view);
    }
    update(u: ViewUpdate): void {
      if (u.docChanged || u.selectionSet || u.viewportChanged) this.ranges = gapRanges(u.view);
    }
  },
);

const gap = Decoration.mark({});

function gapRanges(view: EditorView): DecorationSet {
  const { doc, selection } = view.state;
  const ranges: Range<Decoration>[] = [];
  for (const { from, to } of view.visibleRanges) {
    for (let pos = from; pos <= to; ) {
      const line = doc.lineAt(pos);
      const cursor = selection.ranges.some((r) => doc.lineAt(r.head).number === line.number);
      // From the end of the previous line to the start of the next.
      if (line.length === 0 && line.number > 1 && line.number < doc.lines && !cursor) {
        ranges.push(gap.range(line.from - 1, line.to + 1));
      }
      pos = line.to + 1;
    }
  }
  return Decoration.set(ranges, true);
}

/** .pv-md__line--active on lines with a cursor. */
const activeLine = ViewPlugin.fromClass(
  class {
    decorations: DecorationSet;
    constructor(view: EditorView) {
      this.decorations = activeLines(view);
    }
    update(u: ViewUpdate): void {
      if (u.docChanged || u.selectionSet || u.viewportChanged) this.decorations = activeLines(u.view);
    }
  },
  { decorations: (v) => v.decorations },
);

function activeLines(view: EditorView): DecorationSet {
  const { state } = view;
  const starts = new Set(state.selection.ranges.map((r) => state.doc.lineAt(r.head).from));
  return Decoration.set([...starts].sort((a, b) => a - b).map((at) => Decoration.line({ class: "pv-md__line--active" }).range(at)));
}

/** View-specific extensions (formatted or source). */
function viewFor(mode: MinutesView, hint: string): Extension {
  const live = mode === "rich";
  return [
    placeholder(hint),
    markdownView(live),
    ...(live ? [gaps, EditorView.atomicRanges.of((view) => view.plugin(gaps)?.ranges ?? Decoration.none)] : []),
    EditorView.contentAttributes.of({ class: live ? "pv-md pv-md--rich" : "pv-md pv-md--source" }),
  ];
}

export interface MinutesEditorOptions {
  mode: MinutesView;
  label: string;
  placeholder: string;
  /** Collaboration (Yjs binding, undo); without it the editor keeps its own history. */
  collab?: Extension;
  /** Mod+K: open the link editor. */
  onLink?: () => void;
}

/** Mod+K: the link editor, if the view has one. */
function openLinkEditor(onLink: (() => void) | undefined): () => boolean {
  return () => {
    if (!onLink) return false;
    onLink();
    return true;
  };
}

/** Openable links: http(s) and mailto. */
function openable(href: string): boolean {
  return /^(https?:|mailto:)/i.test(href.trim());
}

/** Ctrl/⌘-click opens a link externally. */
const openLinks = EditorView.domEventHandlers({
  mousedown(e, view) {
    if (!(e.ctrlKey || e.metaKey) || e.button !== 0) return false;
    const pos = view.posAtCoords({ x: e.clientX, y: e.clientY });
    if (pos === null) return false;
    const at = linkAt(view.state.update({ selection: { anchor: pos } }).state);
    if (!at.existing || !openable(at.href)) return false;
    e.preventDefault();
    void window.palaver.openExternal(at.href);
    return true;
  },
});

const focusable =
  "a[href],button:not([disabled]),input:not([disabled]):not([type=hidden]),select:not([disabled]),textarea:not([disabled]),[tabindex]:not([tabindex='-1'])";

/**
 * Escape leaves the editor, which otherwise keeps focus (Tab indents): focus goes to the element before it, usually
 * the format toolbar. On Xbox the controller's B ends in Escape (lib/gamepad.ts).
 */
function leaveEditor(view: EditorView): boolean {
  const before = [...document.querySelectorAll<HTMLElement>(focusable)].filter(
    (el) =>
      !view.dom.contains(el) &&
      el.getClientRects().length > 0 &&
      (el.compareDocumentPosition(view.dom) & Node.DOCUMENT_POSITION_FOLLOWING) !== 0,
  );
  const target = before.at(-1);
  if (target) target.focus();
  else view.contentDOM.blur();
  return true;
}

/** Editor extensions; `view` is the compartment for the view mode. */
export function minutesExtensions(opts: MinutesEditorOptions): { extensions: Extension; view: Compartment } {
  const view = new Compartment();
  return {
    view,
    extensions: [
      markdown({ base: markdownLanguage, addKeymap: false }),
      opts.collab ?? history(),
      keymap.of([
        // Format shortcuts (FMT_KEYS).
        ...Object.entries(formatKeys).map(([cmd, key]) => ({
          key,
          preventDefault: true,
          run: cmd === "link" ? openLinkEditor(opts.onLink) : formatCommand(cmd as FormatCommand),
        })),
        ...markdownKeymap,
        { key: "Escape", run: leaveEditor },
        ...(opts.collab ? [] : historyKeymap),
        ...defaultKeymap,
        indentWithTab,
      ]),
      EditorView.lineWrapping,
      openLinks,
      activeLine,
      EditorView.contentAttributes.of({ "aria-label": opts.label, "aria-multiline": "true" }),
      view.of(viewFor(opts.mode, opts.placeholder)),
    ],
  };
}

/** Switches a running editor between the formatted view and source. */
export function setMinutesView(editor: EditorView, compartment: Compartment, mode: MinutesView, hint: string): void {
  editor.dispatch({ effects: compartment.reconfigure(viewFor(mode, hint)) });
}

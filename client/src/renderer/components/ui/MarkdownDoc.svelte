<!-- SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard -->
<!-- SPDX-License-Identifier: AGPL-3.0-or-later -->
<script lang="ts">
  import { EditorState, Prec } from "@codemirror/state";
  import { EditorView, keymap } from "@codemirror/view";
  import { onMount, untrack } from "svelte";
  import { yCollab, yUndoManagerKeymap } from "y-codemirror.next";
  import type { Awareness } from "y-protocols/awareness";
  import * as Y from "yjs";

  import type { EditorOps, MinutesEditorControl } from "../../lib/minutes-control.svelte";
  import { minutesExtensions, setMinutesView } from "../../lib/minutes-editor";
  import { applyLink, formatCommand, formatState, type LinkAt, linkAt, removeLink } from "../../lib/minutes-format";
  import type { MinutesView } from "../../../shared/bridge";

  interface Props {
    /** The shared Markdown text. */
    text: Y.Text;
    /** Others' cursors and names. */
    awareness?: Awareness | undefined;
    /** Read only. */
    readonly?: boolean;
    mode: MinutesView;
    label: string;
    placeholder: string;
    /** Link to FormatToolbar. */
    control: MinutesEditorControl;
  }

  let { text, awareness, readonly = false, mode, label, placeholder, control }: Props = $props();

  let host = $state<HTMLDivElement>();
  let editor: EditorView | undefined;
  let compartment: ReturnType<typeof minutesExtensions>["view"] | undefined;

  onMount(() => {
    if (!host) return;
    const { extensions, view: views } = untrack(() =>
      minutesExtensions({
        mode,
        label,
        placeholder,
        // Undo own edits only.
        collab: yCollab(text, awareness ?? null, { undoManager: new Y.UndoManager(text) }),
        onLink: () => {
          control.openLink();
        },
      }),
    );
    compartment = views;
    const locked = untrack(() => readonly);
    editor = new EditorView({
      parent: host,
      doc: text.toJSON(),
      extensions: [
        // Yjs undo/redo keys.
        Prec.high(keymap.of(yUndoManagerKeymap)),
        extensions,
        EditorState.readOnly.of(locked),
        EditorView.editable.of(!locked),
        EditorView.updateListener.of((u) => {
          if (u.docChanged || u.selectionSet) control.update(formatState(u.state));
        }),
      ],
    });
    const view = editor;
    // Toolbar operations; target: link being edited.
    let target: LinkAt | null = null;
    const ops: EditorOps = {
      run: (cmd) => {
        formatCommand(cmd)(view);
        view.focus();
      },
      link: () => {
        target = linkAt(view.state);
        return { href: target.href, text: target.text, needsText: target.needsText, existing: target.existing };
      },
      applyLink: (href, label) => {
        if (target) applyLink(target, href, label)(view);
        target = null;
        view.focus();
      },
      removeLink: () => {
        if (target) removeLink(target)(view);
        target = null;
        view.focus();
      },
      insert: (typed) => {
        view.dispatch(view.state.replaceSelection(typed));
        view.focus();
      },
      focus: () => {
        view.focus();
      },
    };
    untrack(() => {
      control.attach(ops, formatState(view.state));
    });
    return () => {
      control.detach(ops);
      view.destroy();
      editor = undefined;
    };
  });

  $effect(() => {
    const m = mode;
    const hint = placeholder;
    if (editor && compartment) setMinutesView(editor, compartment, m, hint);
  });
</script>

<!-- MarkdownDoc as CodeMirror editor. -->
<div class="doc" bind:this={host}></div>

<style>
  /* No own scrolling. */
  .doc :global(.cm-editor) {
    height: auto;
    background: transparent;
  }
  .doc :global(.cm-editor.cm-focused) {
    outline: none;
  }
  .doc :global(.cm-scroller) {
    overflow: visible;
    font: inherit;
    line-height: inherit;
  }
  /* Own caret in brass. */
  .doc :global(.cm-editor .cm-content) {
    caret-color: var(--brass);
  }
  .doc :global(.cm-content) {
    padding: 0;
  }
  /* Heading spacing as padding (CodeMirror line measuring). */
  .doc :global(.cm-line.pv-md__h1) {
    margin: 0;
    padding: 0 0 var(--space-1);
  }
  .doc :global(.cm-line.pv-md__h2) {
    margin: 0;
    padding: var(--space-3) 0 var(--space-1);
  }
  .doc :global(.cm-line.pv-md__h3) {
    margin: 0;
    padding: var(--space-2) 0 0;
  }
  /* No top space on the first line. */
  .doc :global(.cm-content > .cm-line:first-child) {
    padding-top: 0;
  }
  .doc :global(.cm-line) {
    position: relative;
    min-height: 24px;
    padding: 0;
  }
  .doc :global(.pv-md--source .cm-line) {
    min-height: 22px;
  }
  .doc :global(.cm-placeholder) {
    color: var(--fg-subtle);
  }
  /* Strikethrough. */
  .doc :global(.pv-md__del) {
    text-decoration: line-through;
    text-decoration-color: var(--fg-subtle);
  }
  /* Others' carets as .pv-md__caret. */
  .doc :global(.cm-ySelectionCaret) {
    border-left-width: 1px;
    border-right-width: 1px;
  }
  .doc :global(.cm-ySelectionCaretDot) {
    display: none;
  }
  .doc :global(.cm-ySelectionInfo) {
    top: auto;
    bottom: 1.15em;
    left: -1px;
    padding: 0 5px;
    border-radius: 4px 4px 4px 0;
    color: var(--on-peer);
    font: 600 var(--pv-ts-micro) var(--pv-sans);
    opacity: 1;
    pointer-events: none;
  }
</style>

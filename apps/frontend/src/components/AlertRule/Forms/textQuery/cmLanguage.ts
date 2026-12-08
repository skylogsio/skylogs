import { HighlightStyle, StreamLanguage, syntaxHighlighting } from "@codemirror/language";
import type { Extension } from "@codemirror/state";
import { EditorView } from "@codemirror/view";
import { tags } from "@lezer/highlight";
import { alpha, type Theme } from "@mui/material";

import type { ResolvedTheme } from "@/hooks";

interface QueryStreamState {
  expectValue: boolean;
}

export const textQueryLanguage = StreamLanguage.define<QueryStreamState>({
  startState: () => ({ expectValue: false }),

  token(stream, state) {
    if (stream.eatSpace()) {
      return null;
    }

    if (stream.match("&&") || stream.match("||")) {
      state.expectValue = false;
      return "operator";
    }

    const ch = stream.peek();
    if (ch === "(" || ch === ")") {
      stream.next();
      state.expectValue = false;
      return "paren";
    }

    if (ch === "!") {
      stream.next();
      state.expectValue = false;
      return "operator";
    }

    if (ch === ":") {
      stream.next();
      state.expectValue = true;
      return "punctuation";
    }

    if (state.expectValue) {
      if (ch === '"') {
        stream.next();
        while (!stream.eol()) {
          const next = stream.next();
          if (next === "\\") {
            stream.next();
          } else if (next === '"') {
            break;
          }
        }
        state.expectValue = false;
        return "string";
      }

      if (stream.match(/^[^\s()&|!]+/)) {
        state.expectValue = false;
        return "string";
      }
    }

    if (stream.match(/^[a-zA-Z0-9_.-]+/)) {
      return "propertyName";
    }

    stream.next();
    return null;
  }
});

export function createTextQueryTheme(resolvedTheme: ResolvedTheme, muiTheme: Theme): Extension[] {
  const isDark = resolvedTheme === "dark";
  const palette = (muiTheme.vars ?? muiTheme).palette;

  const highlightStyle = HighlightStyle.define([
    {
      tag: tags.propertyName,
      color: isDark ? palette.primary.light : palette.primary.dark,
      fontWeight: "600"
    },
    {
      tag: tags.string,
      color: palette.info.dark
    },
    {
      tag: tags.operator,
      color: palette.warning.dark,
      fontWeight: "700"
    },
    {
      tag: tags.bracket,
      color: palette.success.dark,
      fontWeight: "700"
    },
    {
      tag: tags.punctuation,
      color: palette.text.secondary
    }
  ]);

  const editorTheme = EditorView.theme(
    {
      "&": {
        backgroundColor: "transparent",
        color: palette.text.primary,
        fontSize: "0.875rem",
        fontFamily: "ui-monospace, SFMono-Regular, Menlo, Monaco, Consolas, monospace"
      },
      "&.cm-focused": {
        outline: "none"
      },
      ".cm-scroller": {
        minHeight: "88px",
        maxHeight: "220px",
        overflow: "auto",
        fontFamily: "inherit",
        lineHeight: "1.6"
      },
      ".cm-content": {
        padding: "2px 0",
        caretColor: palette.primary.main
      },
      ".cm-line": {
        padding: 0
      },
      ".cm-placeholder": {
        color: palette.text.disabled,
        fontStyle: "normal"
      },
      ".cm-cursor, .cm-dropCursor": {
        borderLeftColor: palette.primary.main,
        borderLeftWidth: "2px"
      },
      "&.cm-focused .cm-selectionBackground, .cm-selectionBackground, ::selection": {
        backgroundColor: alpha(muiTheme.palette.primary.main, 0.28)
      },
      ".cm-matchingBracket": {
        backgroundColor: alpha(muiTheme.palette.success.main, isDark ? 0.22 : 0.14),
        outline: `1px solid ${alpha(muiTheme.palette.success.main, isDark ? 0.5 : 0.35)}`,
        borderRadius: "2px"
      },
      ".cm-tooltip": {
        zIndex: `${muiTheme.zIndex.modal + 1} !important`,
        backgroundColor: palette.background.paper,
        border: `1px solid ${palette.divider}`,
        borderRadius: "8px",
        boxShadow: muiTheme.shadows[6],
        overflow: "hidden"
      },
      ".cm-tooltip.cm-tooltip-autocomplete": {
        marginTop: "6px",
        minWidth: "240px",
        maxWidth: "420px"
      },
      ".cm-tooltip.cm-tooltip-autocomplete > ul": {
        maxHeight: "220px",
        fontFamily: "ui-monospace, SFMono-Regular, Menlo, Monaco, Consolas, monospace",
        fontSize: "0.8125rem"
      },
      ".cm-tooltip.cm-tooltip-autocomplete > ul > li": {
        padding: "6px 12px",
        color: palette.text.primary
      },
      ".cm-tooltip.cm-tooltip-autocomplete > ul > li[aria-selected]": {
        backgroundColor: palette.action.selected,
        color: palette.text.primary
      },
      ".cm-tooltip.cm-tooltip-autocomplete > ul > li:hover": {
        backgroundColor: palette.action.hover
      },
      ".cm-completionLabel": {
        fontFamily: "inherit"
      },
      ".cm-completionDetail": {
        marginLeft: "8px",
        color: palette.text.secondary,
        fontStyle: "normal",
        fontSize: "0.75rem"
      },
      ".cm-completionMatchedText": {
        textDecoration: "none",
        fontWeight: "700",
        color: palette.primary.main
      },
      ".cm-lintRange-error": {
        backgroundImage: "none",
        textDecoration: `underline wavy ${palette.error.main}`,
        textUnderlineOffset: "3px"
      },
      ".cm-tooltip-lint": {
        padding: "6px 10px",
        fontSize: "0.75rem",
        color: palette.error.main
      },
      ".cm-diagnostic-error": {
        borderLeft: `3px solid ${palette.error.main}`,
        paddingLeft: "8px"
      },
      ".cm-loading-tooltip": {
        display: "flex",
        alignItems: "center",
        gap: "8px",
        padding: "8px 12px",
        fontSize: "0.8125rem",
        color: palette.text.secondary,
        minWidth: "200px"
      },
      ".cm-error-tooltip": {
        display: "flex",
        alignItems: "center",
        padding: "8px 12px",
        fontSize: "0.8125rem",
        color: palette.error.main,
        minWidth: "220px"
      },
      ".cm-empty-tooltip": {
        display: "flex",
        alignItems: "center",
        padding: "8px 12px",
        fontSize: "0.8125rem",
        color: palette.text.secondary,
        minWidth: "200px"
      },
      ".cm-loading-spinner": {
        width: "14px",
        height: "14px",
        borderRadius: "50%",
        border: `2px solid ${palette.divider}`,
        borderTopColor: palette.primary.main,
        animation: "cm-spin 0.7s linear infinite",
        flexShrink: 0
      },
      "@keyframes cm-spin": {
        to: {
          transform: "rotate(360deg)"
        }
      }
    },
    { dark: isDark }
  );

  return [editorTheme, syntaxHighlighting(highlightStyle)];
}

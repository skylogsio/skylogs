"use client";

import { useEffect, useMemo, useRef, useState } from "react";

import {
  acceptCompletion,
  autocompletion,
  type Completion,
  type CompletionContext,
  type CompletionResult,
  completionStatus,
  startCompletion
} from "@codemirror/autocomplete";
import { bracketMatching } from "@codemirror/language";
import { type Diagnostic, linter } from "@codemirror/lint";
import { Compartment, EditorState, StateEffect, StateField } from "@codemirror/state";
import {
  EditorView,
  keymap,
  placeholder,
  showTooltip,
  type Tooltip,
  tooltips
} from "@codemirror/view";
import { Box, FormControl, FormHelperText, InputLabel, useTheme } from "@mui/material";
import { useQuery, useQueryClient } from "@tanstack/react-query";

import {
  getAlertRuleDataSourcesByAlertType,
  getAlertRuleLabels,
  getAlertRuleLabelValues,
  getDataSourceAlertName
} from "@/api/alertRule";
import type { DataSourceType } from "@/features/DataSource/dataSource.utils";
import { useCurrentTheme } from "@/hooks";

import { createTextQueryTheme, textQueryLanguage } from "./cmLanguage";
import { validateTextQuery } from "./parser";
import { formatValueOnly, getTriggerContext } from "./suggestions";

export interface TextQueryEditorProps {
  value: string;
  onChange: (value: string) => void;
  error?: boolean;
  helperText?: string;
  type: Extract<DataSourceType, "prometheus" | "pmm" | "grafana">;
  alertId?: string;
}

const QUERY_PLACEHOLDER = "alertname:HighRequestLatency && ( severity:critical || ! job:api )";

type StatusTooltipPayload =
  | { kind: "loading"; pos: number }
  | { kind: "error"; pos: number; message: string }
  | { kind: "empty"; pos: number; message: string }
  | null;

const setStatusTooltip = StateEffect.define<StatusTooltipPayload>();

const statusTooltipField = StateField.define<Tooltip | null>({
  create: () => null,
  update(value, tr) {
    for (const effect of tr.effects) {
      if (effect.is(setStatusTooltip)) {
        const payload = effect.value;
        if (!payload) {
          return null;
        }
        const safePos = Math.max(0, Math.min(payload.pos, tr.state.doc.length));
        return {
          pos: safePos,
          above: false,
          create: () => {
            const dom = document.createElement("div");
            if (payload.kind === "loading") {
              dom.className = "cm-loading-tooltip";
              const spinner = document.createElement("span");
              spinner.className = "cm-loading-spinner";
              const text = document.createElement("span");
              text.textContent = "Loading suggestions...";
              dom.appendChild(spinner);
              dom.appendChild(text);
            } else if (payload.kind === "error") {
              dom.className = "cm-error-tooltip";
              dom.textContent = payload.message;
            } else {
              dom.className = "cm-empty-tooltip";
              dom.textContent = payload.message;
            }
            return { dom };
          }
        };
      }
    }
    if (value && tr.docChanged) {
      return { ...value, pos: tr.changes.mapPos(value.pos) };
    }
    return value;
  },
  provide: (field) => showTooltip.from(field)
});

const NON_EMPTY_STALE_TIME = (query: { state: { data: unknown } }) =>
  Array.isArray(query.state.data) && query.state.data.length > 0 ? 5 * 60 * 1000 : 0;

function hasNonEmptyData(data: unknown): boolean {
  return Array.isArray(data) && data.length > 0;
}

export default function TextQueryEditor({
  value,
  onChange,
  error,
  helperText,
  type
}: TextQueryEditorProps) {
  const muiTheme = useTheme();
  const { resolvedMode } = useCurrentTheme();
  const queryClient = useQueryClient();

  const containerRef = useRef<HTMLDivElement | null>(null);
  const viewRef = useRef<EditorView | null>(null);
  const themeCompartmentRef = useRef(new Compartment());

  const onChangeRef = useRef(onChange);
  onChangeRef.current = onChange;

  const typeRef = useRef(type);
  typeRef.current = type;

  const [isFocused, setIsFocused] = useState(false);

  useQuery({
    queryKey: ["prometheus-label"],
    queryFn: () => getAlertRuleLabels(),
    staleTime: NON_EMPTY_STALE_TIME,
    retry: 1
  });

  const completionSource = useMemo(() => {
    return async (context: CompletionContext): Promise<CompletionResult | null> => {
      const text = context.state.doc.toString();
      const trigger = getTriggerContext(text, context.pos);

      if (!trigger) {
        return null;
      }

      if (trigger.mode === "key") {
        const hasCached = hasNonEmptyData(queryClient.getQueryData(["prometheus-label"]));
        if (!hasCached) {
          viewRef.current?.dispatch({
            effects: setStatusTooltip.of({ kind: "loading", pos: context.pos })
          });
        }
        try {
          const labels = await queryClient.query({
            queryKey: ["prometheus-label"],
            queryFn: () => getAlertRuleLabels(),
            staleTime: NON_EMPTY_STALE_TIME,
            retry: 1
          });

          if (context.aborted) {
            viewRef.current?.dispatch({ effects: setStatusTooltip.of(null) });
            return null;
          }

          const labelsList = Array.from(new Set(labels ?? []));
          if (labelsList.length === 0) {
            viewRef.current?.dispatch({
              effects: setStatusTooltip.of({
                kind: "empty",
                pos: context.pos,
                message: "No keys returned from server."
              })
            });
            return null;
          }

          viewRef.current?.dispatch({ effects: setStatusTooltip.of(null) });

          const options: Completion[] = labelsList.map((keyName) => ({
            label: keyName,
            type: "property",
            apply: (view, _completion, from, to) => {
              const insert = `${keyName}:`;
              view.dispatch({
                changes: { from, to, insert },
                selection: { anchor: from + insert.length }
              });
              queueMicrotask(() => startCompletion(view));
            }
          }));

          return {
            from: trigger.start,
            to: trigger.end,
            options,
            validFor: /^[a-zA-Z0-9_.-]*$/
          };
        } catch {
          if (context.aborted) {
            viewRef.current?.dispatch({ effects: setStatusTooltip.of(null) });
            return null;
          }
          viewRef.current?.dispatch({
            effects: setStatusTooltip.of({
              kind: "error",
              pos: context.pos,
              message: "Failed to load suggestions. Click or type to retry."
            })
          });
          return null;
        }
      }

      const activeKey = trigger.key;
      const alertType = typeRef.current;
      const valueFrom = trigger.start + activeKey.length + 1;

      const isDataSource =
        activeKey === "data-source" ||
        activeKey === "prometheus_instance" ||
        activeKey === "grafana_instance";
      const isAlertName = activeKey === "data-source-alert-name" || activeKey === "alertname";
      const targetQueryKey = isDataSource
        ? ["alert-rule-data-source", alertType]
        : isAlertName
          ? ["all-alert-rule-names", alertType]
          : ["prometheus-label-value", activeKey];

      if (!hasNonEmptyData(queryClient.getQueryData(targetQueryKey))) {
        viewRef.current?.dispatch({
          effects: setStatusTooltip.of({ kind: "loading", pos: context.pos })
        });
      }

      try {
        let rawValues: string[] = [];

        if (isDataSource) {
          const dataSources = await queryClient.query({
            queryKey: ["alert-rule-data-source", alertType],
            queryFn: () => getAlertRuleDataSourcesByAlertType(alertType),
            staleTime: NON_EMPTY_STALE_TIME,
            retry: 1
          });
          rawValues = (dataSources ?? []).map((ds) => ds.name);
        } else if (isAlertName) {
          rawValues =
            (await queryClient.query({
              queryKey: ["all-alert-rule-names", alertType],
              queryFn: () => getDataSourceAlertName(alertType),
              staleTime: NON_EMPTY_STALE_TIME,
              retry: 1
            })) ?? [];
        } else {
          rawValues =
            (await queryClient.query({
              queryKey: ["prometheus-label-value", activeKey],
              queryFn: () => getAlertRuleLabelValues(activeKey),
              staleTime: NON_EMPTY_STALE_TIME,
              retry: 1
            })) ?? [];
        }

        if (context.aborted) {
          viewRef.current?.dispatch({ effects: setStatusTooltip.of(null) });
          return null;
        }

        if (rawValues.length === 0) {
          viewRef.current?.dispatch({
            effects: setStatusTooltip.of({
              kind: "empty",
              pos: context.pos,
              message: `No values found for "${activeKey}".`
            })
          });
          return null;
        }

        viewRef.current?.dispatch({ effects: setStatusTooltip.of(null) });

        const options: Completion[] = rawValues.map((val) => ({
          label: val,
          type: "text",
          apply: (view, _completion, from, to) => {
            const insert = formatValueOnly(val);
            view.dispatch({
              changes: { from, to, insert },
              selection: { anchor: from + insert.length }
            });
          }
        }));

        return {
          from: valueFrom,
          to: trigger.end,
          options,
          validFor: /^[^\s()&|!]*$/
        };
      } catch {
        if (context.aborted) {
          viewRef.current?.dispatch({ effects: setStatusTooltip.of(null) });
          return null;
        }
        viewRef.current?.dispatch({
          effects: setStatusTooltip.of({
            kind: "error",
            pos: context.pos,
            message: "Failed to load suggestions. Click or type to retry."
          })
        });
        return null;
      }
    };
  }, [queryClient]);

  useEffect(() => {
    const parent = containerRef.current;
    if (!parent) {
      return;
    }

    const state = EditorState.create({
      doc: value,
      extensions: [
        textQueryLanguage,
        bracketMatching(),
        EditorView.lineWrapping,
        placeholder(QUERY_PLACEHOLDER),
        statusTooltipField,
        linter(
          (view) => {
            const text = view.state.doc.toString();
            if (!text.trim()) {
              return [];
            }
            const result = validateTextQuery(text);
            if (result.valid) {
              return [];
            }
            const from = Math.max(0, Math.min(result.from ?? 0, text.length));
            const rawTo = result.to ?? text.length;
            const to = Math.max(from, Math.min(rawTo, text.length));
            const adjustedFrom = to === from && from > 0 ? from - 1 : from;
            const diagnostics: Diagnostic[] = [
              {
                from: adjustedFrom,
                to: Math.max(adjustedFrom + 1, to),
                severity: "error",
                message: result.error
              }
            ];
            return diagnostics;
          },
          { delay: 250 }
        ),
        tooltips({
          position: "fixed"
        }),
        themeCompartmentRef.current.of(createTextQueryTheme(resolvedMode, muiTheme)),
        autocompletion({
          override: [completionSource],
          activateOnTyping: true,
          closeOnBlur: true,
          icons: false
        }),
        keymap.of([{ key: "Tab", run: acceptCompletion }]),
        EditorView.domEventHandlers({
          keydown: (event, view) => {
            if (event.key === "Escape") {
              if (view.state.field(statusTooltipField, false)) {
                event.stopPropagation();
                view.dispatch({ effects: setStatusTooltip.of(null) });
              } else if (completionStatus(view.state) === "active") {
                event.stopPropagation();
              }
            }
            return false;
          },
          mousedown: (_event, view) => {
            queueMicrotask(() => {
              const text = view.state.doc.toString();
              const caret = view.state.selection.main.head;
              if (getTriggerContext(text, caret) && completionStatus(view.state) === null) {
                startCompletion(view);
              }
            });
            return false;
          },
          focus: (_event, view) => {
            setIsFocused(true);
            const text = view.state.doc.toString();
            const caret = view.state.selection.main.head;
            if (getTriggerContext(text, caret) && completionStatus(view.state) === null) {
              queueMicrotask(() => startCompletion(view));
            }
            return false;
          },
          blur: (_event, view) => {
            setIsFocused(false);
            view.dispatch({ effects: setStatusTooltip.of(null) });
            return false;
          }
        }),
        EditorView.updateListener.of((update) => {
          if (update.docChanged) {
            const nextValue = update.state.doc.toString();
            onChangeRef.current(nextValue);

            const caret = update.state.selection.main.head;
            const trigger = getTriggerContext(nextValue, caret);
            if (trigger && completionStatus(update.state) === null) {
              queueMicrotask(() => startCompletion(update.view));
            }
          }
        })
      ]
    });

    const view = new EditorView({ state, parent });
    viewRef.current = view;

    return () => {
      view.destroy();
      viewRef.current = null;
    };
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [completionSource]);

  useEffect(() => {
    const view = viewRef.current;
    if (!view) {
      return;
    }
    view.dispatch({
      effects: themeCompartmentRef.current.reconfigure(createTextQueryTheme(resolvedMode, muiTheme))
    });
  }, [resolvedMode, muiTheme]);

  useEffect(() => {
    const view = viewRef.current;
    if (!view) {
      return;
    }
    const currentDoc = view.state.doc.toString();
    if (currentDoc !== value) {
      view.dispatch({
        changes: { from: 0, to: currentDoc.length, insert: value }
      });
    }
  }, [value]);

  const isDark = resolvedMode === "dark";
  const filledBg = isDark ? "rgba(255, 255, 255, 0.09)" : "rgba(0, 0, 0, 0.06)";
  const filledHoverBg = isDark ? "rgba(255, 255, 255, 0.13)" : "rgba(0, 0, 0, 0.09)";

  return (
    <FormControl fullWidth error={error} variant="filled">
      <InputLabel
        shrink
        focused={isFocused}
        error={error}
        sx={{
          color: "text.secondary",
          "&.Mui-focused": {
            color: error ? "error.main" : "primary.main"
          }
        }}
      >
        Query
      </InputLabel>
      <Box
        onClick={() => viewRef.current?.focus()}
        sx={{
          position: "relative",
          bgcolor: isFocused ? filledHoverBg : filledBg,
          borderRadius: "0.55rem",
          px: "12px",
          pt: "25px",
          pb: "8px",
          cursor: "text",
          transition: "background-color 200ms cubic-bezier(0, 0, 0.2, 1)",
          ...(error && {
            boxShadow: `inset 0 0 0 1px ${muiTheme.palette.error.main}`
          }),
          "&:hover": {
            bgcolor: filledHoverBg
          }
        }}
      >
        <Box ref={containerRef} dir="ltr" />
      </Box>
      {helperText ? <FormHelperText>{helperText}</FormHelperText> : null}
    </FormControl>
  );
}

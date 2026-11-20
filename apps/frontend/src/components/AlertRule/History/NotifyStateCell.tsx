"use client";

import { useState } from "react";
import { Box, IconButton, Tooltip } from "@mui/material";
import { HiCheckCircle, HiXCircle } from "react-icons/hi";

import type { IAlertRule, IDeliveryCounts } from "@/@types/alertRule";
import NotifyStateModal from "./NotifyStateModal";

interface NotifyStateCellProps {
  alertRuleId: IAlertRule["id"];
  historyId?: string;
  deliveryCounts?: IDeliveryCounts;
}

export default function NotifyStateCell({
  alertRuleId,
  historyId,
  deliveryCounts
}: NotifyStateCellProps) {
  const [open, setOpen] = useState(false);

  const isError = Boolean(deliveryCounts && deliveryCounts.failed > 0);
  const isSuccess = Boolean(deliveryCounts && !isError && deliveryCounts.sent > 0);

  if (!deliveryCounts || (!isError && !isSuccess)) {
    const emptyTooltip = !deliveryCounts
      ? "No notification data available"
      : "No notifications dispatched";

    return (
      <Tooltip title={emptyTooltip} arrow placement="top">
        <Box
          component="span"
          sx={(theme) => ({
            display: "inline-flex",
            alignItems: "center",
            gap: 0.6,
            height: 24,
            px: 1,
            borderRadius: "999px",
            fontSize: 11,
            fontWeight: 500,
            whiteSpace: "nowrap",
            userSelect: "none",
            cursor: "pointer",
            color: theme.palette.text.secondary,
            backgroundColor: `color-mix(in srgb, ${theme.palette.text.secondary} 6%, transparent)`,
            border: `1px solid color-mix(in srgb, ${theme.palette.text.secondary} 16%, transparent)`,
            transition: "all 150ms ease",
            "&:hover": {
              color: theme.palette.text.primary,
              backgroundColor: `color-mix(in srgb, ${theme.palette.text.secondary} 12%, transparent)`,
              borderColor: `color-mix(in srgb, ${theme.palette.text.secondary} 26%, transparent)`
            },
            ...theme.applyStyles("dark", {
              backgroundColor: `color-mix(in srgb, ${theme.palette.text.secondary} 10%, transparent)`,
              borderColor: `color-mix(in srgb, ${theme.palette.text.secondary} 22%, transparent)`,
              "&:hover": {
                backgroundColor: `color-mix(in srgb, ${theme.palette.text.secondary} 16%, transparent)`,
                borderColor: `color-mix(in srgb, ${theme.palette.text.secondary} 32%, transparent)`
              }
            })
          })}
        >
          <span>None</span>
        </Box>
      </Tooltip>
    );
  }

  const tooltipText = isError
    ? `Notification failed (${deliveryCounts.failed} failed, ${deliveryCounts.sent} sent) - Click to view details`
    : `Notification sent (${deliveryCounts.sent} sent) - Click to view details`;

  return (
    <>
      <Tooltip title={tooltipText} arrow placement="top">
        <IconButton
          size="small"
          aria-label="Notify State"
          onClick={(e) => {
            e.stopPropagation();
            setOpen(true);
          }}
          sx={{
            color: isError ? "var(--mui-palette-error-main)" : "var(--mui-palette-success-main)",
            "&:hover": {
              backgroundColor: isError
                ? "color-mix(in srgb, var(--mui-palette-error-main) 12%, transparent)"
                : "color-mix(in srgb, var(--mui-palette-success-main) 12%, transparent)"
            }
          }}
        >
          {isError ? <HiXCircle size={20} /> : <HiCheckCircle size={20} />}
        </IconButton>
      </Tooltip>
      {open && (
        <NotifyStateModal
          open={open}
          onClose={() => setOpen(false)}
          alertRuleId={alertRuleId}
          historyId={historyId}
          deliveryCounts={deliveryCounts}
        />
      )}
    </>
  );
}

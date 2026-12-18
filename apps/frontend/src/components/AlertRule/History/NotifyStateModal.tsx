"use client";

import { Box, Chip, CircularProgress, Stack, Typography } from "@mui/material";
import { useQuery } from "@tanstack/react-query";
import JsonView from "@uiw/react-json-view";
import { githubDarkTheme } from "@uiw/react-json-view/githubDark";
import { githubLightTheme } from "@uiw/react-json-view/githubLight";

import type { IAlertRule, IDeliveryCounts } from "@/@types/alertRule";
import { getAlertRuleHistoryFailures } from "@/api/alertRule";
import ModalContainer from "@/components/Modal";
import { useCurrentTheme } from "@/hooks";

interface NotifyStateModalProps {
  open: boolean;
  onClose: () => void;
  alertRuleId: IAlertRule["id"];
  historyId?: string;
  deliveryCounts?: IDeliveryCounts;
}

export default function NotifyStateModal({
  open,
  onClose,
  alertRuleId,
  historyId,
  deliveryCounts
}: NotifyStateModalProps) {
  const { isDark } = useCurrentTheme();

  const { data, isLoading, error } = useQuery({
    queryKey: ["alertRuleHistoryFailures", alertRuleId, historyId],
    queryFn: () => getAlertRuleHistoryFailures(alertRuleId, historyId!),
    enabled: open && Boolean(alertRuleId && historyId),
    staleTime: 60 * 1000
  });

  return (
    <ModalContainer
      title="Notify State"
      maxWidth="550px"
      open={open}
      onClose={onClose}
    >
      <Stack spacing={2} sx={{ mt: 1 }}>
        {deliveryCounts && (
          <Stack direction="row" spacing={1} sx={{ alignItems: "center" }}>
            <Chip
              size="small"
              color="success"
              variant="outlined"
              label={`Sent: ${deliveryCounts.sent}`}
            />
            <Chip
              size="small"
              color={deliveryCounts.failed > 0 ? "error" : "default"}
              variant="outlined"
              label={`Failed: ${deliveryCounts.failed}`}
            />
          </Stack>
        )}
        <Box
          sx={{
            borderRadius: 2,
            maxHeight: "65vh",
            overflow: "auto",
            p: 2,
            bgcolor: "background.default",
            border: 1,
            borderColor: "divider",
            "& .w-json-view-container": { backgroundColor: "transparent !important" }
          }}
        >
          {isLoading ? (
            <Stack sx={{ alignItems: "center", py: 4 }}>
              <CircularProgress size={24} />
            </Stack>
          ) : error ? (
            <Typography variant="body2" color="error">
              {(error as any)?.response?.data?.message ||
                "Failed to load notification failures."}
            </Typography>
          ) : (
            <JsonView
              value={data ?? { data: [] }}
              style={isDark ? githubDarkTheme : githubLightTheme}
              enableClipboard
              displayDataTypes={false}
            />
          )}
        </Box>
      </Stack>
    </ModalContainer>
  );
}

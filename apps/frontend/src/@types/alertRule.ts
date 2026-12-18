import type { IEndpoint } from "@/@types/endpoint";
import type { ITeam } from "@/@types/team";
import type { IUser } from "@/@types/user";
import { type AlertRuleType } from "@/utils/alertRuleUtils";

export interface IAlertRuleCreateData {
  endpoints: IEndpoint[];
  users: IUser[];
}

export interface IZabbixCreateData {
  actions: string[];
  hosts: string[];
  severities: string[];
}

export type AlertRuleStatus = "resolved" | "warning" | "critical" | "triggered" | "unknown";

export type QueryAstNode =
  | {
      token: {
        type: "LITERAL";
        literal: string;
      };
    }
  | {
      token: {
        type: "AND" | "OR" | "XOR";
      };
      left: QueryAstNode;
      right: QueryAstNode;
    }
  | {
      token: {
        type: "NOT";
      };
      right: QueryAstNode;
    };

export interface IAlertRule {
  accessLevel: "readonly" | "manage";
  apiToken?: string;
  name: string;
  type: AlertRuleType;
  userId: string;
  acknowledgedBy: string | null;
  acknowledgedByName: string | null;
  acknowledgedAt?: string | null;
  isAcknowledged?: boolean;
  enableAutoResolve: boolean;
  autoResolveMinutes: number;
  updated_at: Date;
  created_at: Date;
  endpointIds: string[];
  userIds: string[];
  id: string;
  ownerName: string;
  hasActionAccess: boolean;
  status_label: AlertRuleStatus;
  statusLabel: AlertRuleStatus;
  is_silent: boolean;
  isSilent: boolean;
  isPinned: boolean;
  isPrivate: boolean;
  count_endpoints: number;
  tags: string[];
  description?: string;
  teamIds?: string[];
  showAcknowledgeBtn?: boolean;
  queryType?: "dynamic" | "textQuery";
  extraField?: Array<{ key: string; value: string }>;
  dataSourceId?: string;
  dataSourceAlertName?: string;
  dataSourceIds?: string[];
  dataSourceLabels?: string[];
  queryString?: string;
  queryText?: string;
  queryObject?: QueryAstNode | null;
  dataviewName?: string;
  dataviewTitle?: string;
  conditionType?: "greaterOrEqual" | "lessOrEqual";
  countDocument?: number;
  minutes?: number;
}

export interface IZabbixAlertRule extends IAlertRule {
  actions?: string[];
  hosts?: string[];
  severities?: string[];
}

export interface IAlertRuleEndpoints {
  alertEndpoints: Array<IEndpoint>;
  selectableEndpoints: Array<IEndpoint>;
}

export interface IAlertRuleAccess {
  alertUsers: Array<IUser>;
  selectableUsers: Array<IUser>;
  alertTeams: Array<ITeam>;
  selectableTeams: Array<ITeam>;
}

export interface IAccessOption {
  type: "team" | "user";
  id: string;
  label: string;
}

export interface IDeliveryCounts {
  sent: number;
  failed: number;
}

export interface IAlertRuleHistoryFailuresResponse {
  endpointId: string;
  endpointName: string;
  endpointType: string;
  lastError: string;
}

export interface IApiAndNotificationAlertRuleHistory {
  alertRuleId: string;
  alertRuleName: string;
  instance: string;
  description: string;
  summary: string;
  state: number;
  status: AlertRuleStatus;
  updatedAt: string;
  createdAt: string;
  id: string;
  deliveryCounts?: IDeliveryCounts;
}

export interface IElasticAlertHistory {
  alertRuleId: string;
  alertRuleName: string;
  dataSourceId: string;
  dataviewName: string;
  dataviewTitle: string;
  queryString: string;
  minutes: number;
  countDocument: number;
  currentCountDocument: number;
  state: number;
  updatedAt: string;
  createdAt: string;
  id: string;
  deliveryCounts?: IDeliveryCounts;
}

export interface IVictoriaLogsAlertHistory {
  alertRuleId: string;
  alertRuleName: string;
  dataSourceId: string;
  dataviewName: string;
  dataviewTitle: string;
  queryString: string;
  minutes: number;
  countDocument: number;
  currentCountDocument: number;
  state: number;
  updatedAt: string;
  createdAt: string;
  id: string;
  deliveryCounts?: IDeliveryCounts;
}

export interface IApiAlertRuleInstance {
  alertRuleId: string;
  alertRuleName: string;
  instance: string;
  job: string;
  state: number;
  description: string;
  summary: string;
  updated_at: string;
  created_at: string;
  historyId: string;
  name: string | null;
  file: string;
  fileName: string;
  updatedAt: string;
  id: string;
  status: AlertRuleStatus;
}

export interface IAlertRuleHistoryInstance {
  dataSourceId: string;
  dataSourceName: string;
  alertRuleName: string;
  dataSourceAlertName: string;
  labels: Record<string, string>;
  annotations: Record<string, string>;
  alertRuleId: string;
  skylogsStatus: number;
}

export interface IPrometheusAlertHistory {
  alertRuleId: string;
  alerts: IAlertRuleHistoryInstance[];
  state: number;
  countResolve: number;
  countFire: number;
  updatedAt: string;
  createdAt: string;
  id: string;
  deliveryCounts?: IDeliveryCounts;
}

export interface IGrafanaAndPmmAlertHistory {
  alerts: IAlertRuleHistoryInstance[];
  dataSourceId: string;
  dataSourceName: string;
  alertRuleId: string;
  status: "firing" | "resolved";
  groupLabels: Record<string, string>;
  commonLabels: Record<string, string>;
  commonAnnotations: Record<string, string>;
  externalURL: string;
  groupKey: string;
  truncatedAlerts: number;
  orgId: number;
  title: string;
  message: string;
  updatedAt: string;
  createdAt: string;
  id: string;
  deliveryCounts?: IDeliveryCounts;
}
export interface IZabbixAlertHistory {
  dataSourceId: string;
  dataSourceName: string;
  alert_message: string;
  alert_subject: string;
  event_date: string;
  event_id: string;
  event_name: string;
  event_nseverity: string;
  event_opdata: string;
  event_recovery_date: string;
  event_recovery_time: string;
  event_severity: string;
  event_source: string;
  event_tags: string;
  event_time: string;
  event_update_action: string;
  event_update_date: string;
  event_update_message: string;
  event_update_status: string;
  event_update_time: string;
  event_update_user: string;
  event_value: string;
  host_ip: string;
  host_name: string;
  trigger_description: string;
  trigger_id: string;
  use_default_message: string;
  zabbix_url: string;
  skylogs_endpoint: string;
  host_host: string;
  action_name: string;
  timestamp: string;
  event_duration: string;
  trigger_name: string;
  host_id: string;
  trigger_url: string | null;
  event_status: "PROBLEM" | "RESOLVE";
  event: string;

  generatedFields: {
    color: number;
    url: string;
    title: string;
    footer: {
      text: string;
    };
    fields: {
      name: string;
      value: string;
      inline?: string;
    }[];
  };

  alertRuleId: string;
  alertRuleName: string;
  updatedAt: string;
  createdAt: string;
  id: string;
  deliveryCounts?: IDeliveryCounts;
}

export interface IZabbixHistoryInstance extends IZabbixAlertHistory {}

interface ISentryBaseHistory {
  message: string;
  description: string;
  url: string;
  dataSourceAlertName: string;
  dataSourceId: string;
  dataSourceName: string;
  alertRuleId: string;
  alertRuleName: string;
  updatedAt: string;
  createdAt: string;
  id: string;
  deliveryCounts?: IDeliveryCounts;
}

interface ISentryEventHistory extends ISentryBaseHistory {
  action: Extract<AlertRuleStatus, "triggered">;
  data: { event: object; triggered_rule: string };
  title: string;
}

interface ISentryMetricHistory extends ISentryBaseHistory {
  action: Exclude<AlertRuleStatus, "triggered">;
  data: {
    description_text: string;
    description_title: string;
    web_url: string;
    metric_alert: object;
  };
}

export type ISentryAlertHistory = ISentryEventHistory | ISentryMetricHistory;

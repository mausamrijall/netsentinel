export type Severity = 'critical' | 'high' | 'medium' | 'low'
export type AnomalyType =
  | 'unmapped_port'
  | 'wildcard_binding'
  | 'unknown_process'
  | 'shadow_endpoint'
  | 'process_change'
  | 'rapid_flap'
  | 'privilege_escalation'
  | 'high_risk_port'

export interface Host {
  agent_id: string
  hostname: string
  status: 'active' | 'inactive' | 'error'
  last_seen: string
  sockets_count: number
  process_count: number
}

export interface SocketBinding {
  protocol: string
  local_addr: string
  local_port: number
  state: string
  uid: number
  rx_queue: number
  tx_queue: number
  timestamp: number
}

export interface ProcessInfo {
  pid: number
  ppid: number
  comm: string
  cmdline: string
  binary_path: string
  uid: number
  gid: number
  user: string
  cgroup: string
}

export interface SocketSnapshot {
  host_id: string
  sequence_no: number
  timestamp: number
  sockets: SocketBinding[]
  processes: Record<number, ProcessInfo>
  hash: string
}

export interface Anomaly {
  id: number
  type: AnomalyType
  severity: Severity
  confidence: number
  port: number
  process_name: string
  process_user: string
  host_id: string
  first_seen: string
  occurrence_count: number
  resolved: boolean
}

export interface AnomalyAlert {
  id: string
  host_id: string
  timestamp: string
  anomalies: Anomaly[]
}

export interface APIResponse<T> {
  success: boolean
  data?: T
  error?: string
  message?: string
}

export interface AlertStats {
  total: number
  critical: number
  high: number
  medium: number
  low: number
  unresolved: number
}

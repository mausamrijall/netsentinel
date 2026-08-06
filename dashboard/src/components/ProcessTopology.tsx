'use client'

import { useAPI } from '@/hooks/useAPI'

// Mirrors SnapshotResponse in internal/telemetry/gateway.go. Snapshots record
// socket and process counts only; the per-process detail the agent collects is
// not yet stored or served, so there is no process table to render here.
interface Snapshot {
  id: number
  host_id: string
  sequence_no: number
  timestamp: string
  snapshot_hash: string
  sockets_count: number
  processes_count: number
  created_at: string
}

export function ProcessTopology({ hostId }: { hostId?: string }) {
  const processInterval = parseInt(process.env.NEXT_PUBLIC_PROCESS_REFRESH_INTERVAL || '10000')
  const { data: snapshots, loading, error } = useAPI<Snapshot[]>(
    `/api/v1/snapshots/${encodeURIComponent(hostId ?? '')}`,
    { interval: processInterval, autoFetch: Boolean(hostId) }
  )

  // The endpoint orders by created_at DESC.
  const latest = snapshots?.[0]

  return (
    <div className="p-6 bg-white rounded-lg shadow">
      <h2 className="text-xl font-bold mb-4">Socket Snapshot</h2>

      {!hostId && <p className="text-gray-500">Select a host to view its snapshots.</p>}
      {hostId && loading && <p className="text-gray-500">Loading snapshot...</p>}
      {hostId && error && <p className="text-red-500">Error: {error.message}</p>}
      {hostId && !loading && !error && !latest && (
        <p className="text-gray-500">No snapshots recorded for this host yet.</p>
      )}

      {latest && (
        <>
          <div className="grid grid-cols-2 gap-4 mb-4">
            <div className="p-4 bg-gray-50 rounded">
              <p className="text-sm text-gray-600">Listening Sockets</p>
              <p className="text-2xl font-bold">{latest.sockets_count}</p>
            </div>
            <div className="p-4 bg-gray-50 rounded">
              <p className="text-sm text-gray-600">Processes</p>
              <p className="text-2xl font-bold">{latest.processes_count}</p>
            </div>
          </div>

          <div className="text-sm text-gray-600 space-y-1">
            <p>Host: {latest.host_id}</p>
            <p>Sequence: #{latest.sequence_no}</p>
            <p>Captured: {new Date(latest.timestamp).toLocaleString()}</p>
            <p className="font-mono text-xs break-all">Hash: {latest.snapshot_hash}</p>
          </div>

          {snapshots && snapshots.length > 1 && (
            <p className="mt-4 text-xs text-gray-500">
              Showing the most recent of {snapshots.length} snapshots.
            </p>
          )}
        </>
      )}
    </div>
  )
}

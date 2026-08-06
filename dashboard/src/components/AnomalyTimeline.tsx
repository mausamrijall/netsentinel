'use client'

import { useAPI } from '@/hooks/useAPI'
import { useState } from 'react'

// Mirrors AnomalyResponse in internal/telemetry/gateway.go. The detector emits
// lowercase severities ("critical", "high", ...) but the dead-man's switch uses
// "CRITICAL", so every comparison here normalizes case rather than trusting it.
interface Anomaly {
  id: number
  host_id: string
  type: string
  severity: string
  confidence: number
  port: number
  process_name: string
  process_user: string
  first_seen: string
  occurrence_count: number
  resolved: boolean
}

const SEVERITY_STYLES: Record<string, string> = {
  critical: 'bg-red-100 text-red-800 border-red-300',
  high: 'bg-orange-100 text-orange-800 border-orange-300',
  medium: 'bg-yellow-100 text-yellow-800 border-yellow-300',
  low: 'bg-blue-100 text-blue-800 border-blue-300',
}

const FILTERS = ['all', 'critical', 'high', 'medium', 'low', 'unresolved']

export function AnomalyTimeline() {
  const anomalyInterval = parseInt(process.env.NEXT_PUBLIC_ANOMALY_REFRESH_INTERVAL || '5000')
  const { data: anomalies, loading, error } = useAPI<Anomaly[]>('/api/v1/anomalies', {
    interval: anomalyInterval,
  })

  const [filter, setFilter] = useState<string>('all')

  const getSeverityColor = (severity: string) =>
    SEVERITY_STYLES[severity?.toLowerCase()] ?? 'bg-gray-100 text-gray-800 border-gray-300'

  const filtered = anomalies?.filter((a) => {
    if (filter === 'all') return true
    if (filter === 'unresolved') return !a.resolved
    return a.severity?.toLowerCase() === filter
  })

  return (
    <div className="p-6 bg-white rounded-lg shadow">
      <h2 className="text-xl font-bold mb-4">Anomalies Detected</h2>

      {/* Filter Buttons */}
      <div className="mb-4 flex gap-2 flex-wrap">
        {FILTERS.map((f) => (
          <button
            key={f}
            onClick={() => setFilter(f)}
            className={`px-3 py-1 rounded-full text-sm font-semibold transition ${
              filter === f
                ? 'bg-blue-500 text-white'
                : 'bg-gray-200 text-gray-700 hover:bg-gray-300'
            }`}
          >
            {f.toUpperCase()}
          </button>
        ))}
      </div>

      {loading && <p className="text-gray-500">Loading anomalies...</p>}
      {error && <p className="text-red-500">Error: {error.message}</p>}

      {!loading && !error && filtered && filtered.length === 0 && (
        <p className="text-gray-500">No anomalies detected</p>
      )}

      {!loading && !error && filtered && filtered.length > 0 && (
        <div className="space-y-3 max-h-96 overflow-y-auto">
          {filtered.map((anomaly) => (
            <div key={anomaly.id} className={`p-4 rounded-lg border-l-4 ${getSeverityColor(anomaly.severity)}`}>
              <div className="flex items-start justify-between">
                <div>
                  <div className="font-semibold">{anomaly.type}</div>

                  {anomaly.process_name && (
                    <div className="text-xs mt-2 opacity-75">
                      Process: {anomaly.process_name}
                      {anomaly.process_user && ` - User: ${anomaly.process_user}`}
                    </div>
                  )}

                  {/* Port is an int, not optional: 0 means the anomaly is not port-scoped. */}
                  {anomaly.port > 0 && (
                    <div className="text-xs mt-1 opacity-75">
                      Port: {anomaly.port}
                    </div>
                  )}

                  <div className="text-xs mt-1 opacity-75">
                    Host: {anomaly.host_id}
                    {anomaly.occurrence_count > 1 && ` - Seen ${anomaly.occurrence_count}x`}
                  </div>

                  <div className="text-xs mt-2 opacity-60">
                    {new Date(anomaly.first_seen).toLocaleString()}
                    {anomaly.confidence > 0 &&
                      ` - ${Math.round(anomaly.confidence * 100)}% confidence`}
                  </div>
                </div>

                <div className="ml-4 text-xs">
                  <span className={`px-2 py-1 rounded font-semibold ${getSeverityColor(anomaly.severity)}`}>
                    {anomaly.severity?.toUpperCase()}
                  </span>
                  {anomaly.resolved && (
                    <div className="mt-2 text-green-600 font-semibold">✓ RESOLVED</div>
                  )}
                </div>
              </div>
            </div>
          ))}
        </div>
      )}
    </div>
  )
}

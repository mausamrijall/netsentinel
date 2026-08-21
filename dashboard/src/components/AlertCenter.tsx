'use client'

import { useEffect, useState } from 'react'
import { useAPI } from '@/hooks/useAPI'
import { useWebSocket } from '@/hooks/useWebSocket'
import { Anomaly } from '@/types'
import { AlertTriangle, Check, X } from 'lucide-react'
import clsx from 'clsx'

type FilterType = 'all' | 'critical' | 'unresolved'

interface AlertStats {
  id: number
  type: string
  severity: 'critical' | 'high' | 'medium' | 'low'
  port: number
  process_name: string
  host_id: string
  timestamp: string
  resolved: boolean
}

export function AlertCenter() {
  const { get, post } = useAPI()
  const [alerts, setAlerts] = useState<AlertStats[]>([])
  const [filter, setFilter] = useState<FilterType>('unresolved')
  const [loading, setLoading] = useState(true)

  // Fetch initial alerts
  useEffect(() => {
    const fetchAlerts = async () => {
      try {
        let query = '/api/v1/anomalies?limit=100'
        if (filter === 'unresolved') {
          query += '&unresolved=true'
        }

        const data = await get<any[]>(query)
        if (data) {
          setAlerts(
            data.map((a) => ({
              id: a.id,
              type: a.type,
              severity: a.severity,
              port: a.port,
              process_name: a.process_name,
              host_id: a.host_id,
              timestamp: a.first_seen,
              resolved: a.resolved,
            }))
          )
        }
      } catch (error) {
        console.error('Failed to fetch alerts:', error)
      } finally {
        setLoading(false)
      }
    }

    fetchAlerts()
  }, [filter, get])

  // WebSocket for real-time alerts
  useWebSocket({
    onMessage: (anomaly: Anomaly) => {
      const newAlert = {
        id: anomaly.id,
        type: anomaly.type,
        severity: anomaly.severity,
        port: anomaly.port,
        process_name: anomaly.process_name,
        host_id: anomaly.host_id,
        timestamp: anomaly.first_seen,
        resolved: anomaly.resolved,
      }
      setAlerts((prev) => [newAlert, ...prev].slice(0, 100))
    },
  })

  const handleResolve = async (alertId: number) => {
    try {
      await post(`/api/v1/anomalies/${alertId}/resolve`)
      setAlerts((prev) =>
        prev.map((a) => (a.id === alertId ? { ...a, resolved: true } : a))
      )
    } catch (error) {
      console.error('Failed to resolve alert:', error)
    }
  }

  const filtered = alerts.filter((alert) => {
    if (filter === 'critical') {
      return alert.severity === 'critical'
    }
    if (filter === 'unresolved') {
      return !alert.resolved
    }
    return true
  })

  if (loading) {
    return <div className="bg-white rounded-lg shadow p-6 h-96 animate-pulse" />
  }

  return (
    <div className="bg-white rounded-lg shadow p-6">
      <div className="flex items-center justify-between mb-4">
        <h2 className="text-xl font-bold text-gray-900">Real-Time Alerts</h2>
        <div className="flex gap-2">
          <button
            onClick={() => setFilter('all')}
            className={clsx(
              'px-3 py-1 rounded text-sm font-medium',
              filter === 'all'
                ? 'bg-blue-500 text-white'
                : 'bg-gray-200 text-gray-700 hover:bg-gray-300'
            )}
          >
            All
          </button>
          <button
            onClick={() => setFilter('critical')}
            className={clsx(
              'px-3 py-1 rounded text-sm font-medium',
              filter === 'critical'
                ? 'bg-critical text-white'
                : 'bg-gray-200 text-gray-700 hover:bg-gray-300'
            )}
          >
            Critical
          </button>
          <button
            onClick={() => setFilter('unresolved')}
            className={clsx(
              'px-3 py-1 rounded text-sm font-medium',
              filter === 'unresolved'
                ? 'bg-orange-500 text-white'
                : 'bg-gray-200 text-gray-700 hover:bg-gray-300'
            )}
          >
            Unresolved
          </button>
        </div>
      </div>

      <div className="space-y-2 max-h-96 overflow-y-auto">
        {filtered.length === 0 ? (
          <p className="text-gray-500 text-center py-8">No alerts</p>
        ) : (
          filtered.map((alert) => (
            <div
              key={alert.id}
              className={clsx(
                'border rounded-lg p-3 flex items-start justify-between',
                {
                  'border-critical bg-red-50': alert.severity === 'critical',
                  'border-high bg-orange-50': alert.severity === 'high',
                  'border-medium bg-yellow-50': alert.severity === 'medium',
                  'border-low bg-green-50': alert.severity === 'low',
                }
              )}
            >
              <div className="flex-1">
                <div className="flex items-center gap-2">
                  <AlertTriangle
                    size={16}
                    className={clsx({
                      'text-critical': alert.severity === 'critical',
                      'text-high': alert.severity === 'high',
                      'text-medium': alert.severity === 'medium',
                      'text-low': alert.severity === 'low',
                    })}
                  />
                  <span className="font-semibold text-gray-900">{alert.type}</span>
                  <span className="text-xs bg-gray-200 px-2 py-1 rounded">
                    {alert.severity.toUpperCase()}
                  </span>
                </div>
                <div className="text-sm text-gray-600 mt-1">
                  <span>{alert.process_name}</span> on port <span className="font-mono">{alert.port}</span> @{' '}
                  <span className="font-mono text-xs">{alert.host_id}</span>
                </div>
                <div className="text-xs text-gray-500 mt-1">
                  {new Date(alert.timestamp).toLocaleString()}
                </div>
              </div>
              <button
                onClick={() => handleResolve(alert.id)}
                disabled={alert.resolved}
                className={clsx('flex-shrink-0 ml-4', {
                  'text-green-600 hover:text-green-700': !alert.resolved,
                  'text-gray-400 cursor-not-allowed': alert.resolved,
                })}
                title={alert.resolved ? 'Resolved' : 'Mark as resolved'}
              >
                {alert.resolved ? <Check size={20} /> : <X size={20} />}
              </button>
            </div>
          ))
        )}
      </div>
    </div>
  )
}

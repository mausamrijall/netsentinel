'use client'

import { useAPI } from '@/hooks/useAPI'
import { useEffect, useState } from 'react'

// Mirrors HostInfo in internal/telemetry/gateway.go. Status is the agent
// lifecycle vocabulary the heartbeat monitor writes, not online/offline.
interface Agent {
  agent_id: string
  hostname: string
  status: 'active' | 'inactive' | 'critical' | 'error'
  last_seen: string
  sockets_count: number
  process_count: number
  anomalies_count: number
}

interface Stats {
  totalAgents: number
  onlineAgents: number
  offlineAgents: number
  totalProcesses: number
  totalAnomalies: number
}

export function NodeOverview() {
  const agentInterval = parseInt(process.env.NEXT_PUBLIC_AGENT_REFRESH_INTERVAL || '30000')
  const { data: agents, loading, error } = useAPI<Agent[]>('/api/v1/nodes', {
    interval: agentInterval,
  })

  const [stats, setStats] = useState<Stats>({
    totalAgents: 0,
    onlineAgents: 0,
    offlineAgents: 0,
    totalProcesses: 0,
    totalAnomalies: 0,
  })

  useEffect(() => {
    if (!agents) return

    // Seeded from zero rather than the previous stats: folding into the old
    // value made every refresh add the same agents again.
    setStats(
      agents.reduce(
        (acc, agent) => ({
          totalAgents: acc.totalAgents + 1,
          onlineAgents: acc.onlineAgents + (agent.status === 'active' ? 1 : 0),
          offlineAgents: acc.offlineAgents + (agent.status !== 'active' ? 1 : 0),
          totalProcesses: acc.totalProcesses + agent.process_count,
          totalAnomalies: acc.totalAnomalies + agent.anomalies_count,
        }),
        {
          totalAgents: 0,
          onlineAgents: 0,
          offlineAgents: 0,
          totalProcesses: 0,
          totalAnomalies: 0,
        }
      )
    )
  }, [agents])

  const getStatusColor = (status: string) => {
    switch (status) {
      case 'active':
        return 'text-green-600 bg-green-50'
      case 'critical':
      case 'error':
        return 'text-red-600 bg-red-50'
      case 'inactive':
        return 'text-yellow-600 bg-yellow-50'
      default:
        return 'text-gray-600 bg-gray-50'
    }
  }

  return (
    <div className="space-y-4">
      {/* Summary Cards */}
      <div className="grid grid-cols-1 md:grid-cols-5 gap-4">
        <div className="bg-white p-4 rounded-lg shadow">
          <p className="text-sm text-gray-500">Total Agents</p>
          <p className="text-3xl font-bold text-gray-900">{stats.totalAgents}</p>
        </div>
        <div className="bg-white p-4 rounded-lg shadow">
          <p className="text-sm text-gray-500">Online</p>
          <p className="text-3xl font-bold text-green-600">{stats.onlineAgents}</p>
        </div>
        <div className="bg-white p-4 rounded-lg shadow">
          <p className="text-sm text-gray-500">Offline</p>
          <p className="text-3xl font-bold text-red-600">{stats.offlineAgents}</p>
        </div>
        <div className="bg-white p-4 rounded-lg shadow">
          <p className="text-sm text-gray-500">Total Processes</p>
          <p className="text-3xl font-bold text-blue-600">{stats.totalProcesses}</p>
        </div>
        <div className="bg-white p-4 rounded-lg shadow">
          <p className="text-sm text-gray-500">Anomalies</p>
          <p className="text-3xl font-bold text-orange-600">{stats.totalAnomalies}</p>
        </div>
      </div>

      {/* Agent List */}
      <div className="bg-white p-6 rounded-lg shadow">
        <h2 className="text-xl font-bold mb-4">Connected Agents</h2>

        {loading && <p className="text-gray-500">Loading agents...</p>}
        {error && <p className="text-red-500">Error: {error.message}</p>}

        {!loading && !error && agents && agents.length === 0 && (
          <p className="text-gray-500">No agents connected</p>
        )}

        {!loading && !error && agents && agents.length > 0 && (
          <div className="overflow-x-auto">
            <table className="w-full text-sm">
              <thead className="border-b">
                <tr>
                  <th className="text-left py-2">Hostname</th>
                  <th className="text-left py-2">Status</th>
                  <th className="text-right py-2">Processes</th>
                  <th className="text-right py-2">Anomalies</th>
                  <th className="text-left py-2">Last Seen</th>
                </tr>
              </thead>
              <tbody>
                {agents.map((agent) => (
                  <tr key={agent.agent_id} className="border-b hover:bg-gray-50">
                    <td className="py-3">{agent.hostname}</td>
                    <td className="py-3">
                      <span className={`px-3 py-1 rounded-full text-xs font-semibold ${getStatusColor(agent.status)}`}>
                        {agent.status.toUpperCase()}
                      </span>
                    </td>
                    <td className="py-3 text-right font-semibold">{agent.process_count}</td>
                    <td className="py-3 text-right font-semibold text-orange-600">{agent.anomalies_count}</td>
                    <td className="py-3">{new Date(agent.last_seen).toLocaleString()}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}
      </div>
    </div>
  )
}

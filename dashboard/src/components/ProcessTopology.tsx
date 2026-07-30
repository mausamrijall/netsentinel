'use client'

import { useEffect, useState } from 'react'
import { useAPI } from '@/hooks/useAPI'
import { Host, SocketSnapshot } from '@/types'
import { Server, Network } from 'lucide-react'
import clsx from 'clsx'

export function ProcessTopology() {
  const { get } = useAPI()
  const [hosts, setHosts] = useState<Host[]>([])
  const [selectedHost, setSelectedHost] = useState<string | null>(null)
  const [snapshot, setSnapshot] = useState<SocketSnapshot | null>(null)
  const [loading, setLoading] = useState(true)

  useEffect(() => {
    const fetchHosts = async () => {
      try {
        const data = await get<Host[]>('/nodes')
        if (data && data.length > 0) {
          setHosts(data)
          setSelectedHost(data[0].agent_id)
        }
      } catch (error) {
        console.error('Failed to fetch hosts:', error)
      } finally {
        setLoading(false)
      }
    }

    fetchHosts()
  }, [get])

  useEffect(() => {
    const fetchSnapshot = async () => {
      if (!selectedHost) return

      try {
        const data = await get<SocketSnapshot>(`/snapshots/${selectedHost}`)
        if (data) {
          setSnapshot(data)
        }
      } catch (error) {
        console.error('Failed to fetch snapshot:', error)
      }
    }

    fetchSnapshot()
  }, [selectedHost, get])

  if (loading) {
    return <div className="bg-white rounded-lg shadow p-6 h-96 animate-pulse" />
  }

  return (
    <div className="bg-white rounded-lg shadow p-6">
      <h2 className="text-xl font-bold text-gray-900 mb-4">Process & Socket Topology</h2>

      <div className="grid grid-cols-1 lg:grid-cols-4 gap-4">
        {/* Host list */}
        <div className="lg:col-span-1">
          <h3 className="font-semibold text-gray-700 mb-2">Hosts</h3>
          <div className="space-y-1">
            {hosts.map((host) => (
              <button
                key={host.agent_id}
                onClick={() => setSelectedHost(host.agent_id)}
                className={clsx(
                  'w-full text-left px-3 py-2 rounded text-sm',
                  selectedHost === host.agent_id
                    ? 'bg-blue-500 text-white'
                    : 'bg-gray-100 text-gray-900 hover:bg-gray-200'
                )}
              >
                <div className="flex items-center gap-2">
                  <Server size={14} />
                  <div>
                    <div className="font-medium truncate">{host.hostname}</div>
                    <div className="text-xs opacity-75">
                      {host.status === 'active' ? '🟢' : '🔴'} {host.status}
                    </div>
                  </div>
                </div>
              </button>
            ))}
          </div>
        </div>

        {/* Topology visualization */}
        <div className="lg:col-span-3">
          {snapshot ? (
            <div className="space-y-4">
              {/* Header */}
              <div className="border-b pb-3">
                <p className="text-sm text-gray-600">
                  Snapshot #{snapshot.sequence_no} •{' '}
                  {new Date(snapshot.timestamp).toLocaleString()}
                </p>
              </div>

              {/* Process + Socket info */}
              <div className="space-y-3 max-h-96 overflow-y-auto">
                {snapshot.sockets.slice(0, 20).map((socket, idx) => {
                  const process = snapshot.processes[socket.uid]

                  return (
                    <div
                      key={idx}
                      className="border rounded-lg p-3 bg-gray-50"
                    >
                      <div className="flex items-start gap-2">
                        <Network size={16} className="text-blue-500 flex-shrink-0 mt-1" />
                        <div className="flex-1 min-w-0">
                          <div className="flex items-center gap-2 mb-1">
                            <code className="text-sm font-mono font-semibold">
                              {socket.local_addr}:{socket.local_port}
                            </code>
                            <span className="text-xs bg-gray-300 px-2 py-1 rounded">
                              {socket.protocol.toUpperCase()}
                            </span>
                          </div>

                          {process ? (
                            <div className="text-xs text-gray-600 space-y-0.5">
                              <div>
                                <span className="font-medium">Process:</span>{' '}
                                <span className="font-mono">{process.comm}</span> (PID{' '}
                                {process.pid})
                              </div>
                              <div>
                                <span className="font-medium">User:</span> {process.user}
                              </div>
                              <div>
                                <span className="font-medium">Binary:</span>{' '}
                                <span className="font-mono truncate">
                                  {process.binary_path}
                                </span>
                              </div>
                            </div>
                          ) : (
                            <div className="text-xs text-gray-500">
                              Unknown process (UID: {socket.uid})
                            </div>
                          )}
                        </div>
                      </div>
                    </div>
                  )
                })}

                {snapshot.sockets.length > 20 && (
                  <div className="text-center text-sm text-gray-500 py-2">
                    ... and {snapshot.sockets.length - 20} more sockets
                  </div>
                )}
              </div>

              {/* Statistics */}
              <div className="grid grid-cols-2 gap-2 text-sm">
                <div className="bg-blue-50 p-2 rounded">
                  <div className="font-semibold text-blue-900">
                    {snapshot.sockets.length}
                  </div>
                  <div className="text-xs text-blue-700">Listening Sockets</div>
                </div>
                <div className="bg-green-50 p-2 rounded">
                  <div className="font-semibold text-green-900">
                    {Object.keys(snapshot.processes).length}
                  </div>
                  <div className="text-xs text-green-700">Tracked Processes</div>
                </div>
              </div>
            </div>
          ) : (
            <div className="text-center text-gray-500 py-8">
              {selectedHost ? 'Loading snapshot...' : 'Select a host to view'}
            </div>
          )}
        </div>
      </div>
    </div>
  )
}

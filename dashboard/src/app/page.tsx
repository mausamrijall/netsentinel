'use client'

import { NodeOverview } from '@/components/NodeOverview'
import { ProcessTopology } from '@/components/ProcessTopology'
import { AnomalyTimeline } from '@/components/AnomalyTimeline'
import { AlertCenter } from '@/components/AlertCenter'
import { ExportReportButton } from '@/components/ExportReportButton'
import { useAPI } from '@/hooks/useAPI'

export default function Dashboard() {
  // Snapshots are addressed per host, so the topology panel needs one to query.
  const { data: nodes } = useAPI<{ agent_id: string }[]>('/api/v1/nodes')
  const firstHostId = nodes?.[0]?.agent_id

  return (
    <div className="space-y-6">
      {/* Header */}
      <div className="flex items-start justify-between gap-4">
        <div>
          <h1 className="text-3xl font-bold text-gray-900">Security Monitoring Dashboard</h1>
          <p className="text-gray-600 mt-1">
            Real-time visibility into your infrastructure security posture
          </p>
        </div>
        <ExportReportButton />
      </div>

      {/* Overview Cards */}
      <NodeOverview />

      {/* Main Grid: Topology + Timeline + Alerts */}
      <div className="grid grid-cols-1 lg:grid-cols-3 gap-6">
        {/* Left: Topology (2 columns) */}
        <div className="lg:col-span-2">
          <ProcessTopology hostId={firstHostId} />
        </div>

        {/* Right: Alerts (1 column) */}
        <div>
          <AlertCenter />
        </div>
      </div>

      {/* Timeline */}
      <AnomalyTimeline />
    </div>
  )
}

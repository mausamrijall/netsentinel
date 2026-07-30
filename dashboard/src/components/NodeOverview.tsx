'use client'

import { useEffect, useState } from 'react'
import { useAPI } from '@/hooks/useAPI'
import { Host, AlertStats } from '@/types'
import { Activity, AlertTriangle, Server, TrendingUp } from 'lucide-react'

export function NodeOverview() {
  const { get } = useAPI()
  const [hosts, setHosts] = useState<Host[]>([])
  const [stats, setStats] = useState<AlertStats>({
    total: 0,
    critical: 0,
    high: 0,
    medium: 0,
    low: 0,
    unresolved: 0,
  })
  const [loading, setLoading] = useState(true)

  useEffect(() => {
    const fetchData = async () => {
      try {
        // Fetch hosts
        const hostData = await get<Host[]>('/nodes')
        if (hostData) {
          setHosts(hostData)
        }

        // Fetch anomalies for stats
        const anomalyData = await get<any[]>('/anomalies?limit=1000')
        if (anomalyData) {
          const newStats = {
            total: anomalyData.length,
            critical: anomalyData.filter((a) => a.severity === 'critical').length,
            high: anomalyData.filter((a) => a.severity === 'high').length,
            medium: anomalyData.filter((a) => a.severity === 'medium').length,
            low: anomalyData.filter((a) => a.severity === 'low').length,
            unresolved: anomalyData.filter((a) => !a.resolved).length,
          }
          setStats(newStats)
        }
      } catch (error) {
        console.error('Failed to fetch data:', error)
      } finally {
        setLoading(false)
      }
    }

    fetchData()
    const interval = setInterval(fetchData, 30000) // Refresh every 30 seconds

    return () => clearInterval(interval)
  }, [get])

  if (loading) {
    return (
      <div className="grid grid-cols-1 md:grid-cols-2 lg:grid-cols-4 gap-4">
        {[...Array(4)].map((_, i) => (
          <div key={i} className="bg-gray-200 rounded-lg h-32 animate-pulse" />
        ))}
      </div>
    )
  }

  const cards = [
    {
      title: 'Active Hosts',
      value: hosts.length,
      icon: Server,
      color: 'bg-blue-500',
    },
    {
      title: 'Critical Alerts',
      value: stats.critical,
      icon: AlertTriangle,
      color: 'bg-critical',
    },
    {
      title: 'Unresolved Issues',
      value: stats.unresolved,
      icon: Activity,
      color: 'bg-orange-500',
    },
    {
      title: 'Total Anomalies',
      value: stats.total,
      icon: TrendingUp,
      color: 'bg-purple-500',
    },
  ]

  return (
    <div className="grid grid-cols-1 md:grid-cols-2 lg:grid-cols-4 gap-4">
      {cards.map((card) => {
        const Icon = card.icon
        return (
          <div key={card.title} className="bg-white rounded-lg shadow p-6">
            <div className="flex items-center justify-between">
              <div>
                <p className="text-gray-500 text-sm font-medium">{card.title}</p>
                <p className="text-3xl font-bold text-gray-900 mt-2">{card.value}</p>
              </div>
              <div className={`${card.color} rounded-full p-3`}>
                <Icon className="text-white" size={24} />
              </div>
            </div>
          </div>
        )
      })}
    </div>
  )
}

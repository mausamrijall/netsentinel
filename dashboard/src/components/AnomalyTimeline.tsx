'use client'

import { useEffect, useState, useMemo } from 'react'
import { useAPI } from '@/hooks/useAPI'
import { Anomaly } from '@/types'
import {
  LineChart,
  Line,
  XAxis,
  YAxis,
  CartesianGrid,
  Tooltip,
  Legend,
  ResponsiveContainer,
} from 'recharts'

interface TimeSeriesData {
  timestamp: string
  unmapped_port: number
  wildcard_binding: number
  unknown_process: number
  high_risk_port: number
  other: number
}

export function AnomalyTimeline() {
  const { get } = useAPI()
  const [anomalies, setAnomalies] = useState<Anomaly[]>([])
  const [loading, setLoading] = useState(true)

  useEffect(() => {
    const fetchData = async () => {
      try {
        const data = await get<Anomaly[]>('/anomalies?limit=1000')
        if (data) {
          setAnomalies(data)
        }
      } catch (error) {
        console.error('Failed to fetch anomalies:', error)
      } finally {
        setLoading(false)
      }
    }

    fetchData()
    const interval = setInterval(fetchData, 60000) // Refresh every 60 seconds

    return () => clearInterval(interval)
  }, [get])

  const chartData = useMemo(() => {
    const buckets = new Map<string, Record<string, number>>()
    const now = Date.now()
    const last24h = now - 24 * 60 * 60 * 1000

    // Initialize buckets for last 24 hours
    for (let i = 0; i < 24; i++) {
      const time = new Date(now - i * 60 * 60 * 1000)
      time.setMinutes(0, 0, 0)
      const key = time.toISOString().slice(0, 13) + ':00'
      buckets.set(key, {
        timestamp: key,
        unmapped_port: 0,
        wildcard_binding: 0,
        unknown_process: 0,
        high_risk_port: 0,
        other: 0,
      })
    }

    // Aggregate anomalies by hour
    anomalies.forEach((a) => {
      const time = new Date(a.first_seen)
      if (time.getTime() > last24h) {
        time.setMinutes(0, 0, 0)
        const key = time.toISOString().slice(0, 13) + ':00'

        if (buckets.has(key)) {
          const bucket = buckets.get(key)!
          const type = a.type as keyof TimeSeriesData
          if (type in bucket && type !== 'timestamp') {
            bucket[type]++
          } else {
            bucket.other++
          }
        }
      }
    })

    return Array.from(buckets.values()).sort((a, b) =>
      a.timestamp.localeCompare(b.timestamp)
    )
  }, [anomalies])

  if (loading) {
    return <div className="bg-white rounded-lg shadow p-6 h-96 animate-pulse" />
  }

  return (
    <div className="bg-white rounded-lg shadow p-6">
      <h2 className="text-xl font-bold text-gray-900 mb-4">Anomaly Timeline (24H)</h2>
      <ResponsiveContainer width="100%" height={350}>
        <LineChart data={chartData}>
          <CartesianGrid strokeDasharray="3 3" />
          <XAxis dataKey="timestamp" angle={-45} textAnchor="end" height={100} />
          <YAxis />
          <Tooltip />
          <Legend />
          <Line
            type="monotone"
            dataKey="unmapped_port"
            stroke="#FF9800"
            name="Unmapped Ports"
            dot={false}
          />
          <Line
            type="monotone"
            dataKey="wildcard_binding"
            stroke="#F44336"
            name="Wildcard Bindings"
            dot={false}
          />
          <Line
            type="monotone"
            dataKey="unknown_process"
            stroke="#2196F3"
            name="Unknown Processes"
            dot={false}
          />
          <Line
            type="monotone"
            dataKey="high_risk_port"
            stroke="#9C27B0"
            name="High Risk Ports"
            dot={false}
          />
        </LineChart>
      </ResponsiveContainer>
    </div>
  )
}

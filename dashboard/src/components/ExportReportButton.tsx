'use client'

import { useState } from 'react'
import { generatePDF } from '@/lib/pdf-generator'

// The REST API wraps every payload as {success, data}, and anomaly fields are
// snake_case, so responses need unwrapping and mapping before generatePDF sees
// them.
interface Envelope<T> {
  success: boolean
  data?: T
  error?: string
}

interface NodeInfo {
  agent_id: string
  hostname: string
}

interface AnomalyRecord {
  id: number
  type: string
  severity: string
  confidence: number
  port: number
  process_name: string
}

const apiUrl = process.env.NEXT_PUBLIC_API_URL || 'http://localhost:8080'

async function getJSON<T>(path: string, apiKey?: string): Promise<T> {
  const headers: HeadersInit = { 'Content-Type': 'application/json' }
  if (apiKey) {
    headers['Authorization'] = `Bearer ${apiKey}`
  }

  const response = await fetch(`${apiUrl}${path}`, { method: 'GET', headers })
  if (!response.ok) {
    throw new Error(`${path} returned ${response.status} ${response.statusText}`)
  }

  const body: Envelope<T> = await response.json()
  if (!body.success || body.data === undefined) {
    throw new Error(body.error || `${path} returned an unsuccessful response`)
  }
  return body.data
}

export function ExportReportButton() {
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState<string | null>(null)
  const [savedAs, setSavedAs] = useState<string | null>(null)

  const apiKey = process.env.NEXT_PUBLIC_API_KEY

  const handleExport = async () => {
    setBusy(true)
    setError(null)
    setSavedAs(null)

    try {
      const [nodes, anomalies] = await Promise.all([
        getJSON<NodeInfo[]>('/api/v1/nodes', apiKey),
        getJSON<AnomalyRecord[]>('/api/v1/anomalies', apiKey),
      ])

      // Snapshots are per-host; there is no endpoint returning them all.
      const perHost = await Promise.all(
        nodes.map((node) =>
          getJSON<unknown[]>(`/api/v1/snapshots/${encodeURIComponent(node.agent_id)}`, apiKey)
        )
      )
      const snapshots = perHost.flat()

      const result = await generatePDF(
        {
          agents: nodes,
          snapshots,
          anomalies: anomalies.map((a) => ({
            severity: a.severity || 'low',
            type: a.type || 'unknown',
            port: a.port,
            processName: a.process_name,
            confidence: a.confidence,
          })),
          metrics: [],
          timestamp: new Date(),
        },
        {
          title: 'NetSentinel Security Audit',
          pageSize: (process.env.NEXT_PUBLIC_PDF_PAGE_SIZE as 'A4' | 'Letter') || 'A4',
          orientation:
            (process.env.NEXT_PUBLIC_PDF_ORIENTATION as 'portrait' | 'landscape') || 'portrait',
        }
      )

      if (!result.success) {
        throw new Error(result.message)
      }
      setSavedAs(result.fileName ?? null)
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Unknown error')
    } finally {
      setBusy(false)
    }
  }

  return (
    <div className="flex flex-col items-start gap-1">
      <button
        type="button"
        onClick={handleExport}
        disabled={busy}
        data-testid="export-audit-pdf"
        className="px-4 py-2 rounded-lg font-semibold text-white bg-blue-600 hover:bg-blue-700 disabled:bg-gray-400 disabled:cursor-not-allowed"
      >
        {busy ? 'Generating PDF...' : 'Export Audit PDF'}
      </button>

      {error && (
        <p role="alert" className="text-sm text-red-600">
          Export failed: {error}
        </p>
      )}
      {savedAs && <p className="text-sm text-green-600">Saved {savedAs}</p>}
    </div>
  )
}

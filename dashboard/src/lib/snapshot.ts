// Process Snapshot Capture and Management

export interface ProcessInfo {
  pid: number
  name: string
  user: string
  cpu: number
  memory: number
  state: string
  threads: number
  sockets: number
  createdAt: Date
  isAnomalous: boolean
  anomalyType?: string
}

export interface SystemSnapshot {
  timestamp: Date
  hostname: string
  agents: number
  processesTotal: number
  processesAnomalous: number
  processes: ProcessInfo[]
  memoryUsage: {
    used: number
    total: number
    percentage: number
  }
  cpuUsage: {
    user: number
    system: number
    idle: number
  }
}

export async function captureSystemSnapshot(): Promise<SystemSnapshot> {
  try {
    const apiUrl = process.env.NEXT_PUBLIC_API_URL || 'http://localhost:8080'
    const apiKey = process.env.NEXT_PUBLIC_API_KEY

    const headers: HeadersInit = {
      'Content-Type': 'application/json',
    }

    if (apiKey) {
      headers['Authorization'] = `Bearer ${apiKey}`
    }

    const response = await fetch(`${apiUrl}/api/v1/snapshots/current`, {
      method: 'GET',
      headers,
    })

    if (!response.ok) {
      throw new Error(`Failed to capture snapshot: ${response.statusText}`)
    }

    return await response.json()
  } catch (error) {
    console.error('Snapshot capture failed:', error)
    throw error
  }
}

export function formatProcessInfo(process: ProcessInfo): string {
  return `
PID: ${process.pid}
Name: ${process.name}
User: ${process.user}
CPU: ${process.cpu.toFixed(2)}%
Memory: ${process.memory.toFixed(2)}MB
State: ${process.state}
Threads: ${process.threads}
Sockets: ${process.sockets}
Created: ${new Date(process.createdAt).toISOString()}
${process.isAnomalous ? `⚠️ ANOMALY: ${process.anomalyType}` : ''}
  `.trim()
}

export function exportSnapshotAsCSV(snapshot: SystemSnapshot): string {
  let csv = `NetSentinel Process Snapshot - ${snapshot.timestamp}\n\n`
  csv += `Hostname,${snapshot.hostname}\n`
  csv += `Timestamp,${snapshot.timestamp}\n`
  csv += `Total Agents,${snapshot.agents}\n`
  csv += `Total Processes,${snapshot.processesTotal}\n`
  csv += `Anomalous Processes,${snapshot.processesAnomalous}\n\n`

  csv += `PID,Name,User,CPU%,Memory(MB),State,Threads,Sockets,Anomaly\n`

  snapshot.processes.forEach((p) => {
    csv += `${p.pid},"${p.name}","${p.user}",${p.cpu.toFixed(2)},${p.memory.toFixed(2)},"${p.state}",${p.threads},${p.sockets},"${
      p.isAnomalous ? p.anomalyType : 'Clean'
    }"\n`
  })

  return csv
}

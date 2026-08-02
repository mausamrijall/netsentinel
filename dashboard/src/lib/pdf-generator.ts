// PDF Generation Utility for NetSentinel Reports (Bug 1.3 fix: actual implementation)

import jsPDF from 'jspdf'
import html2canvas from 'html2canvas'

interface PDFOptions {
  title?: string
  author?: string
  subject?: string
  pageSize?: 'A4' | 'Letter'
  orientation?: 'portrait' | 'landscape'
  margins?: number
}

interface ReportData {
  agents: any[]
  snapshots: any[]
  anomalies: any[]
  metrics: any[]
  timestamp: Date
}

export async function generatePDF(data: ReportData, options: PDFOptions = {}) {
  const {
    title = 'NetSentinel Report',
    author = 'NetSentinel',
    subject = 'Security Report',
    pageSize = 'A4',
    orientation = 'portrait',
    margins = 10,
  } = options

  try {
    const pdf = new jsPDF({
      orientation: orientation as 'portrait' | 'landscape',
      unit: 'mm',
      format: pageSize as 'a4' | 'letter',
    })

    // Set document properties
    pdf.setProperties({
      title,
      subject,
      author,
      keywords: ['security', 'audit', 'report'],
    })

    const pageHeight = pdf.internal.pageSize.getHeight()
    const pageWidth = pdf.internal.pageSize.getWidth()
    let yPos = margins

    // Title
    pdf.setFontSize(20)
    pdf.text(title, pageWidth / 2, yPos, { align: 'center' })
    yPos += 15

    // Report Info
    pdf.setFontSize(10)
    pdf.text(`Generated: ${new Date().toLocaleString()}`, margins, yPos)
    yPos += 10

    // Summary Statistics
    pdf.setFontSize(14)
    pdf.text('Summary', margins, yPos)
    yPos += 8

    pdf.setFontSize(11)
    pdf.text(`Total Agents: ${data.agents.length}`, margins + 5, yPos)
    yPos += 6
    pdf.text(`Process Snapshots: ${data.snapshots.length}`, margins + 5, yPos)
    yPos += 6
    pdf.text(`Anomalies Detected: ${data.anomalies.length}`, margins + 5, yPos)
    yPos += 15

    // Anomalies Detail
    if (data.anomalies.length > 0) {
      pdf.setFontSize(14)
      pdf.text('Detected Anomalies', margins, yPos)
      yPos += 8

      pdf.setFontSize(10)
      data.anomalies.slice(0, 10).forEach((anomaly) => {
        if (yPos > pageHeight - margins - 10) {
          pdf.addPage()
          yPos = margins
        }

        pdf.setTextColor(
          anomaly.severity === 'critical' ? 255 : anomaly.severity === 'high' ? 255 : 0,
          anomaly.severity === 'critical' ? 0 : anomaly.severity === 'high' ? 165 : 0,
          0
        )
        pdf.text(`[${anomaly.severity.toUpperCase()}] ${anomaly.type}`, margins + 5, yPos)
        pdf.setTextColor(0, 0, 0)
        yPos += 6

        pdf.setFontSize(9)
        pdf.text(`Port: ${anomaly.port} | Process: ${anomaly.processName}`, margins + 10, yPos)
        yPos += 5
        pdf.text(`Confidence: ${(anomaly.confidence * 100).toFixed(1)}%`, margins + 10, yPos)
        yPos += 8

        pdf.setFontSize(10)
      })

      if (data.anomalies.length > 10) {
        pdf.setFontSize(9)
        pdf.text(`... and ${data.anomalies.length - 10} more anomalies`, margins + 5, yPos)
      }
    }

    const fileName = `netsentinel-report-${new Date().getTime()}.pdf`
    pdf.save(fileName)

    return {
      success: true,
      message: 'PDF generated successfully',
      fileName,
      timestamp: new Date(),
    }
  } catch (error) {
    console.error('PDF generation failed:', error)
    return {
      success: false,
      message: `PDF generation failed: ${error instanceof Error ? error.message : 'Unknown error'}`,
      error,
    }
  }
}

export function formatReportData(data: any) {
  return {
    ...data,
    timestamp: new Intl.DateTimeFormat('en-US', {
      year: 'numeric',
      month: 'long',
      day: 'numeric',
      hour: '2-digit',
      minute: '2-digit',
      second: '2-digit',
    }).format(new Date(data.timestamp)),
  }
}

package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"os"
	"path/filepath"

	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"

	"netsentinel/internal/db"
	"netsentinel/internal/report"
)

func main() {
	hostID := flag.String("host", "", "Host ID to generate report for (required)")
	outputDir := flag.String("output", ".", "Output directory for reports")
	pdfOnly := flag.Bool("pdf-only", false, "Generate PDF only (skip JSON)")
	dbHost := flag.String("db-host", "localhost", "Database host")
	dbPort := flag.String("db-port", "5432", "Database port")
	dbUser := flag.String("db-user", "postgres", "Database user")
	dbPassword := flag.String("db-password", "postgres", "Database password")
	dbName := flag.String("db-name", "netsentinel", "Database name")

	flag.Parse()

	if *hostID == "" {
		fmt.Fprintln(os.Stderr, "Error: --host flag is required")
		flag.PrintDefaults()
		os.Exit(1)
	}

	// Create output directory if needed
	if err := os.MkdirAll(*outputDir, 0755); err != nil {
		log.Fatalf("Failed to create output directory: %v", err)
	}

	// Connect to database
	dsn := fmt.Sprintf(
		"host=%s port=%s user=%s password=%s dbname=%s sslmode=disable",
		*dbHost, *dbPort, *dbUser, *dbPassword, *dbName,
	)

	dbConn, err := gorm.Open(postgres.Open(dsn), &gorm.Config{
		Logger: logger.Default.LogMode(logger.Silent),
	})
	if err != nil {
		log.Fatalf("Failed to connect to database: %v", err)
	}

	log.Printf("Connected to database: %s\n", *dbName)

	// Generate report
	log.Printf("Generating audit report for host: %s\n", *hostID)

	auditReport, err := report.NewAuditReport(dbConn, *hostID)
	if err != nil {
		log.Fatalf("Failed to generate report: %v", err)
	}

	// Generate timestamp for filename
	timestamp := auditReport.ReportDate.Format("2006-01-02_15-04-05")
	baseFilename := filepath.Join(*outputDir, fmt.Sprintf("audit-report_%s_%s", *hostID, timestamp))

	// Generate PDF
	pdfFilename := baseFilename + ".pdf"
	log.Printf("Generating PDF report: %s\n", pdfFilename)

	if err := auditReport.GeneratePDF(pdfFilename); err != nil {
		log.Fatalf("Failed to generate PDF: %v", err)
	}

	fmt.Printf("✓ PDF report generated: %s\n", pdfFilename)

	// Generate JSON (unless PDF-only mode)
	if !*pdfOnly {
		jsonFilename := baseFilename + ".json"
		log.Printf("Generating JSON report: %s\n", jsonFilename)

		jsonData, err := auditReport.GenerateJSON()
		if err != nil {
			log.Fatalf("Failed to generate JSON: %v", err)
		}

		if err := os.WriteFile(jsonFilename, jsonData, 0644); err != nil {
			log.Fatalf("Failed to write JSON file: %v", err)
		}

		fmt.Printf("✓ JSON report generated: %s\n", jsonFilename)
	}

	// Summary
	fmt.Println("\n========================================")
	fmt.Println("Audit Report Summary")
	fmt.Println("========================================")
	fmt.Printf("Host: %s\n", auditReport.Hostname)
	fmt.Printf("Risk Score: %.1f/10.0\n", auditReport.RiskScore)
	fmt.Printf("Total Findings: %d\n", auditReport.FindingsCount)
	fmt.Printf("Total Sockets: %d\n", auditReport.TotalSockets)
	fmt.Printf("Total Processes: %d\n", auditReport.TotalProcesses)
	fmt.Println("\nCompliance Status:")

	for framework, compliant := range auditReport.ComplianceStatus {
		status := "❌ Non-Compliant"
		if compliant {
			status = "✓ Compliant"
		}
		fmt.Printf("  %s: %s\n", framework, status)
	}

	fmt.Printf("\nReports saved to: %s\n", *outputDir)
}

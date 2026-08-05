package db

import (
	"encoding/csv"
	"strings"
	"testing"
	"time"

	"gorm.io/datatypes"
)

// TestExportAsCSVFlushesBeforeReturn is the regression test for the empty-CSV
// export bug. csv.Writer buffers internally, and the flush was deferred, so it
// ran after buf.String() had already been evaluated and every export returned
// an empty body.
func TestExportAsCSVFlushesBeforeReturn(t *testing.T) {
	sr := &SnapshotRecord{
		HostID:         "host-1",
		Timestamp:      time.Date(2026, 8, 5, 12, 0, 0, 0, time.UTC),
		SequenceNo:     42,
		SocketsCount:   1,
		ProcessesCount: 310,
		Data: datatypes.JSON(`{"sockets":[{"protocol":"tcp","local_address":"0.0.0.0",
			"local_port":9200,"remote_address":"","remote_port":0,
			"state":"LISTEN","process_name":"elasticsearch"}]}`),
	}

	out := sr.ExportAsCSV()
	if out == "" {
		t.Fatal("ExportAsCSV returned an empty string")
	}

	if !strings.Contains(out, "host-1") {
		t.Errorf("CSV omits the host id:\n%s", out)
	}
	if !strings.Contains(out, "elasticsearch") || !strings.Contains(out, "9200") {
		t.Errorf("CSV omits the socket row:\n%s", out)
	}

	// The output must be parseable, not merely non-empty. FieldsPerRecord is
	// disabled because the header block and socket table have differing widths.
	rdr := csv.NewReader(strings.NewReader(out))
	rdr.FieldsPerRecord = -1
	records, err := rdr.ReadAll()
	if err != nil {
		t.Fatalf("output is not valid CSV: %v", err)
	}
	if len(records) < 2 {
		t.Errorf("expected multiple CSV rows, got %d", len(records))
	}
}

// TestExportAsCSVWithNoData covers the empty-Data branch, which must still emit
// headers rather than an empty body.
func TestExportAsCSVWithNoData(t *testing.T) {
	sr := &SnapshotRecord{HostID: "bare", Timestamp: time.Now()}

	out := sr.ExportAsCSV()
	if out == "" {
		t.Fatal("ExportAsCSV returned an empty string for a snapshot with no data")
	}
	if !strings.Contains(out, "bare") {
		t.Errorf("CSV omits the host id:\n%s", out)
	}
}

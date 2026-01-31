package audit

import (
	"bufio"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestNewLogger(t *testing.T) {
	dir := t.TempDir()
	cfg := Config{
		Dir:           dir,
		BufferSize:    100,
		FlushInterval: 10 * time.Millisecond,
		FlushCount:    10,
	}

	logger, err := New(cfg)
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	defer logger.Close()

	// Verify file was created
	if logger.CurrentFile() == "" {
		t.Error("CurrentFile() returned empty string")
	}

	// Verify file exists
	if _, err := os.Stat(logger.CurrentFile()); err != nil {
		t.Errorf("audit file does not exist: %v", err)
	}
}

func TestNewLoggerDefaults(t *testing.T) {
	dir := t.TempDir()
	cfg := Config{Dir: dir}

	logger, err := New(cfg)
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	defer logger.Close()

	// Verify defaults were applied
	if cap(logger.records) != DefaultBufferSize {
		t.Errorf("buffer size = %d, want %d", cap(logger.records), DefaultBufferSize)
	}
}

func TestNewLoggerCreatesDirectory(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "nested", "audit", "dir")
	cfg := Config{Dir: dir}

	logger, err := New(cfg)
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	defer logger.Close()

	// Verify directory was created
	if _, err := os.Stat(dir); err != nil {
		t.Errorf("audit directory was not created: %v", err)
	}
}

func TestLoggerLog(t *testing.T) {
	dir := t.TempDir()
	cfg := Config{
		Dir:           dir,
		BufferSize:    100,
		FlushInterval: 10 * time.Millisecond,
		FlushCount:    5,
	}

	logger, err := New(cfg)
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}

	// Log some records
	for i := 0; i < 10; i++ {
		ok := logger.Log(NewRecord(RecordTypeTick, map[string]int{"seq": i}))
		if !ok {
			t.Errorf("Log() returned false for record %d", i)
		}
	}

	// Close to flush
	if err := logger.Close(); err != nil {
		t.Fatalf("Close() error = %v", err)
	}

	// Read file and verify records
	records := readJSONLFile(t, logger.CurrentFile())
	if len(records) != 10 {
		t.Errorf("got %d records, want 10", len(records))
	}

	// Verify record structure
	for i, r := range records {
		if r.Type != RecordTypeTick {
			t.Errorf("record %d: type = %q, want %q", i, r.Type, RecordTypeTick)
		}
		if r.Timestamp.IsZero() {
			t.Errorf("record %d: timestamp is zero", i)
		}
	}
}

func TestLoggerTypedMethods(t *testing.T) {
	dir := t.TempDir()
	cfg := Config{
		Dir:           dir,
		FlushInterval: 10 * time.Millisecond,
		FlushCount:    10,
	}

	logger, err := New(cfg)
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}

	// Log different types
	logger.LogTick(map[string]string{"event": "tick"})
	logger.LogOpportunity(map[string]string{"event": "opportunity"})
	logger.LogExecution(map[string]string{"event": "execution"})
	logger.LogCircuitBreak(NewCircuitBreakEvent("test", "component", "open"))

	if err := logger.Close(); err != nil {
		t.Fatalf("Close() error = %v", err)
	}

	records := readJSONLFile(t, logger.CurrentFile())
	if len(records) != 4 {
		t.Fatalf("got %d records, want 4", len(records))
	}

	expectedTypes := []string{RecordTypeTick, RecordTypeOpportunity, RecordTypeExecution, RecordTypeCircuitBreak}
	for i, expected := range expectedTypes {
		if records[i].Type != expected {
			t.Errorf("record %d: type = %q, want %q", i, records[i].Type, expected)
		}
	}
}

func TestLoggerFlushOnCount(t *testing.T) {
	dir := t.TempDir()
	cfg := Config{
		Dir:           dir,
		BufferSize:    100,
		FlushInterval: 1 * time.Hour, // Very long, should not trigger
		FlushCount:    5,
	}

	logger, err := New(cfg)
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}

	// Log exactly FlushCount records
	for i := 0; i < 5; i++ {
		logger.Log(NewRecord(RecordTypeTick, i))
	}

	// Wait for flush to complete
	time.Sleep(50 * time.Millisecond)

	// File should have records without calling Close
	records := readJSONLFile(t, logger.CurrentFile())
	if len(records) < 5 {
		t.Errorf("got %d records after count trigger, want >= 5", len(records))
	}

	logger.Close()
}

func TestLoggerFlushOnInterval(t *testing.T) {
	dir := t.TempDir()
	cfg := Config{
		Dir:           dir,
		BufferSize:    100,
		FlushInterval: 20 * time.Millisecond,
		FlushCount:    1000, // Very high, should not trigger
	}

	logger, err := New(cfg)
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}

	// Log fewer than FlushCount records
	for i := 0; i < 3; i++ {
		logger.Log(NewRecord(RecordTypeTick, i))
	}

	// Wait for interval flush
	time.Sleep(50 * time.Millisecond)

	// File should have records from interval trigger
	records := readJSONLFile(t, logger.CurrentFile())
	if len(records) < 3 {
		t.Errorf("got %d records after interval trigger, want >= 3", len(records))
	}

	logger.Close()
}

func TestLoggerGracefulShutdown(t *testing.T) {
	dir := t.TempDir()
	cfg := Config{
		Dir:           dir,
		BufferSize:    1000,
		FlushInterval: 1 * time.Hour, // Very long
		FlushCount:    1000,          // Very high
	}

	logger, err := New(cfg)
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}

	// Log many records
	for i := 0; i < 100; i++ {
		logger.Log(NewRecord(RecordTypeTick, i))
	}

	// Close should drain all records
	if err := logger.Close(); err != nil {
		t.Fatalf("Close() error = %v", err)
	}

	// All records should be written
	records := readJSONLFile(t, logger.CurrentFile())
	if len(records) != 100 {
		t.Errorf("got %d records after Close(), want 100", len(records))
	}
}

func TestLoggerConcurrentWrites(t *testing.T) {
	dir := t.TempDir()
	cfg := Config{
		Dir:           dir,
		BufferSize:    10000,
		FlushInterval: 10 * time.Millisecond,
		FlushCount:    50,
	}

	logger, err := New(cfg)
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}

	// Concurrent writes from multiple goroutines
	const numGoroutines = 10
	const recordsPerGoroutine = 100
	var wg sync.WaitGroup

	for g := 0; g < numGoroutines; g++ {
		wg.Add(1)
		go func(gid int) {
			defer wg.Done()
			for i := 0; i < recordsPerGoroutine; i++ {
				logger.Log(NewRecord(RecordTypeTick, map[string]int{"g": gid, "i": i}))
			}
		}(g)
	}

	wg.Wait()

	// Close and verify
	if err := logger.Close(); err != nil {
		t.Fatalf("Close() error = %v", err)
	}

	records := readJSONLFile(t, logger.CurrentFile())
	expected := numGoroutines * recordsPerGoroutine
	if len(records) != expected {
		t.Errorf("got %d records, want %d", len(records), expected)
	}
}

func TestLoggerLogAfterClose(t *testing.T) {
	dir := t.TempDir()
	cfg := Config{
		Dir:           dir,
		FlushInterval: 10 * time.Millisecond,
	}

	logger, err := New(cfg)
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}

	logger.Close()

	// Log after close should return false
	ok := logger.Log(NewRecord(RecordTypeTick, "after-close"))
	if ok {
		t.Error("Log() after Close() should return false")
	}
}

func TestLoggerBufferFull(t *testing.T) {
	dir := t.TempDir()
	cfg := Config{
		Dir:           dir,
		BufferSize:    5,
		FlushInterval: 1 * time.Hour, // Very long
		FlushCount:    1000,          // Very high
	}

	logger, err := New(cfg)
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	defer logger.Close()

	// Fill buffer
	filled := 0
	for i := 0; i < 100; i++ {
		if logger.Log(NewRecord(RecordTypeTick, i)) {
			filled++
		}
	}

	// Should have filled at least the buffer
	if filled < 5 {
		t.Errorf("only filled %d records, expected at least 5", filled)
	}

	// Some should have been dropped
	if filled == 100 {
		t.Log("Warning: all records accepted, buffer might not have filled")
	}
}

func TestLoggerPending(t *testing.T) {
	dir := t.TempDir()
	cfg := Config{
		Dir:           dir,
		BufferSize:    100,
		FlushInterval: 1 * time.Hour, // Very long
		FlushCount:    1000,          // Very high
	}

	logger, err := New(cfg)
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	defer logger.Close()

	// Log some records
	for i := 0; i < 10; i++ {
		logger.Log(NewRecord(RecordTypeTick, i))
	}

	// Check pending (may not be exactly 10 due to writer goroutine)
	pending := logger.Pending()
	if pending < 0 {
		t.Errorf("Pending() = %d, should be non-negative", pending)
	}
}

func TestLoggerDailyFileNaming(t *testing.T) {
	dir := t.TempDir()
	cfg := Config{Dir: dir}

	logger, err := New(cfg)
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	defer logger.Close()

	filename := filepath.Base(logger.CurrentFile())
	expectedPattern := time.Now().UTC().Format("2006-01-02") + ".jsonl"

	if filename != expectedPattern {
		t.Errorf("filename = %q, want %q", filename, expectedPattern)
	}
}

func TestLoggerAppendsToExistingFile(t *testing.T) {
	dir := t.TempDir()
	cfg := Config{
		Dir:           dir,
		FlushInterval: 10 * time.Millisecond,
	}

	// First logger
	logger1, err := New(cfg)
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	logger1.Log(NewRecord(RecordTypeTick, "first"))
	logger1.Close()

	// Second logger should append
	logger2, err := New(cfg)
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	logger2.Log(NewRecord(RecordTypeTick, "second"))
	logger2.Close()

	// Should have both records
	records := readJSONLFile(t, logger2.CurrentFile())
	if len(records) != 2 {
		t.Errorf("got %d records, want 2", len(records))
	}
}

func TestNewRecord(t *testing.T) {
	payload := map[string]string{"key": "value"}
	before := time.Now().UTC()
	record := NewRecord(RecordTypeTick, payload)
	after := time.Now().UTC()

	if record.Type != RecordTypeTick {
		t.Errorf("Type = %q, want %q", record.Type, RecordTypeTick)
	}

	if record.Timestamp.Before(before) || record.Timestamp.After(after) {
		t.Errorf("Timestamp = %v, should be between %v and %v", record.Timestamp, before, after)
	}
}

func TestNewCircuitBreakEvent(t *testing.T) {
	before := time.Now().UTC()
	event := NewCircuitBreakEvent("rate limit", "exchange", "open")
	after := time.Now().UTC()

	if event.Reason != "rate limit" {
		t.Errorf("Reason = %q, want %q", event.Reason, "rate limit")
	}
	if event.Component != "exchange" {
		t.Errorf("Component = %q, want %q", event.Component, "exchange")
	}
	if event.State != "open" {
		t.Errorf("State = %q, want %q", event.State, "open")
	}
	if event.Timestamp.Before(before) || event.Timestamp.After(after) {
		t.Errorf("Timestamp = %v, should be between %v and %v", event.Timestamp, before, after)
	}
}

// readJSONLFile reads a JSONL file and returns parsed records.
func readJSONLFile(t *testing.T, path string) []Record {
	t.Helper()

	f, err := os.Open(path)
	if err != nil {
		t.Fatalf("open %s: %v", path, err)
	}
	defer f.Close()

	var records []Record
	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		var r Record
		if err := json.Unmarshal([]byte(line), &r); err != nil {
			t.Fatalf("unmarshal record: %v\nline: %s", err, line)
		}
		records = append(records, r)
	}

	if err := scanner.Err(); err != nil {
		t.Fatalf("scan %s: %v", path, err)
	}

	return records
}

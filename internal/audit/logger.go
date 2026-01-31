package audit

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"time"
)

const (
	// DefaultBufferSize is the default channel buffer size.
	DefaultBufferSize = 10000

	// DefaultFlushInterval is the default time between batch flushes.
	DefaultFlushInterval = 100 * time.Millisecond

	// DefaultFlushCount is the default record count trigger for flush.
	DefaultFlushCount = 100
)

// Config holds configuration for the audit logger.
type Config struct {
	Dir           string        // Directory for audit files
	BufferSize    int           // Channel buffer size (default 10000)
	FlushInterval time.Duration // Time between flushes (default 100ms)
	FlushCount    int           // Record count trigger for flush (default 100)
}

// DefaultConfig returns a Config with default values.
func DefaultConfig() Config {
	return Config{
		Dir:           "./audit",
		BufferSize:    DefaultBufferSize,
		FlushInterval: DefaultFlushInterval,
		FlushCount:    DefaultFlushCount,
	}
}

// Logger provides async JSONL audit logging with daily file rotation.
// Records are buffered in a channel and batch-written by a background goroutine.
type Logger struct {
	config Config

	records chan Record
	done    chan struct{}
	closed  atomic.Bool
	wg      sync.WaitGroup

	// mu guards file, writer, currentDate, and currentFilePath
	mu              sync.Mutex
	file            *os.File
	writer          *bufio.Writer
	currentDate     string
	currentFilePath string // preserved after Close() for testing
}

// New creates a new audit Logger and starts the background writer.
// The caller must call Close() to ensure graceful shutdown.
func New(cfg Config) (*Logger, error) {
	if cfg.BufferSize <= 0 {
		cfg.BufferSize = DefaultBufferSize
	}
	if cfg.FlushInterval <= 0 {
		cfg.FlushInterval = DefaultFlushInterval
	}
	if cfg.FlushCount <= 0 {
		cfg.FlushCount = DefaultFlushCount
	}
	if cfg.Dir == "" {
		cfg.Dir = "./audit"
	}

	// Ensure audit directory exists
	if err := os.MkdirAll(cfg.Dir, 0755); err != nil {
		return nil, fmt.Errorf("create audit dir: %w", err)
	}

	l := &Logger{
		config:  cfg,
		records: make(chan Record, cfg.BufferSize),
		done:    make(chan struct{}),
	}

	// Open initial file
	if err := l.rotateFile(); err != nil {
		return nil, fmt.Errorf("open initial audit file: %w", err)
	}

	// Start background writer
	l.wg.Add(1)
	go l.writeLoop()

	return l, nil
}

// Log queues a record for async writing. Non-blocking unless buffer is full.
// Returns false if the logger is closed or the buffer is full.
func (l *Logger) Log(record Record) bool {
	// Fast path: check if closed before attempting send
	if l.closed.Load() {
		return false
	}
	select {
	case <-l.done:
		return false
	case l.records <- record:
		return true
	default:
		// Buffer full, drop record (non-blocking)
		return false
	}
}

// LogTick logs a market tick event.
func (l *Logger) LogTick(payload any) bool {
	return l.Log(NewRecord(RecordTypeTick, payload))
}

// LogOpportunity logs an opportunity detection event.
func (l *Logger) LogOpportunity(payload any) bool {
	return l.Log(NewRecord(RecordTypeOpportunity, payload))
}

// LogExecution logs an execution event.
func (l *Logger) LogExecution(payload any) bool {
	return l.Log(NewRecord(RecordTypeExecution, payload))
}

// LogCircuitBreak logs a circuit breaker event.
func (l *Logger) LogCircuitBreak(event CircuitBreakEvent) bool {
	return l.Log(NewRecord(RecordTypeCircuitBreak, event))
}

// Close stops the logger and drains all pending records.
// Blocks until all records are written and file is closed.
func (l *Logger) Close() error {
	// Mark as closed first to reject new Log calls
	l.closed.Store(true)

	// Signal shutdown
	close(l.done)

	// Wait for writer to finish
	l.wg.Wait()

	// Close file
	l.mu.Lock()
	defer l.mu.Unlock()

	var errs []error
	if l.writer != nil {
		if err := l.writer.Flush(); err != nil {
			errs = append(errs, fmt.Errorf("final flush: %w", err))
		}
	}
	if l.file != nil {
		if err := l.file.Sync(); err != nil {
			errs = append(errs, fmt.Errorf("final sync: %w", err))
		}
		if err := l.file.Close(); err != nil {
			errs = append(errs, fmt.Errorf("close file: %w", err))
		}
		l.file = nil
	}

	return errors.Join(errs...)
}

// writeLoop is the background goroutine that batches and writes records.
func (l *Logger) writeLoop() {
	defer l.wg.Done()

	ticker := time.NewTicker(l.config.FlushInterval)
	defer ticker.Stop()

	batch := make([]Record, 0, l.config.FlushCount)

	flush := func() {
		if len(batch) == 0 {
			return
		}
		if err := l.writeBatch(batch); err != nil {
			// In production, this would go to an error handler or metrics
			// For now, we just continue
			_ = err
		}
		batch = batch[:0]
	}

	for {
		select {
		case <-l.done:
			// Drain remaining records
			for {
				select {
				case r := <-l.records:
					batch = append(batch, r)
					if len(batch) >= l.config.FlushCount {
						flush()
					}
				default:
					// Channel empty
					flush()
					return
				}
			}

		case r := <-l.records:
			batch = append(batch, r)
			if len(batch) >= l.config.FlushCount {
				flush()
			}

		case <-ticker.C:
			flush()
		}
	}
}

// writeBatch writes a batch of records to the current file.
func (l *Logger) writeBatch(records []Record) error {
	l.mu.Lock()
	defer l.mu.Unlock()

	// Check for date rotation
	today := time.Now().UTC().Format("2006-01-02")
	if today != l.currentDate {
		if err := l.rotateFileUnlocked(); err != nil {
			return fmt.Errorf("rotate file: %w", err)
		}
	}

	// Write records
	for _, r := range records {
		data, err := json.Marshal(r)
		if err != nil {
			// Skip malformed records
			continue
		}
		if _, err := l.writer.Write(data); err != nil {
			return fmt.Errorf("write record: %w", err)
		}
		if err := l.writer.WriteByte('\n'); err != nil {
			return fmt.Errorf("write newline: %w", err)
		}
	}

	// Flush buffer and sync to disk
	if err := l.writer.Flush(); err != nil {
		return fmt.Errorf("flush buffer: %w", err)
	}
	if err := l.file.Sync(); err != nil {
		return fmt.Errorf("sync file: %w", err)
	}

	return nil
}

// rotateFile opens a new daily file. Caller must not hold mu.
func (l *Logger) rotateFile() error {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.rotateFileUnlocked()
}

// rotateFileUnlocked opens a new daily file. Caller must hold mu.
func (l *Logger) rotateFileUnlocked() error {
	// Close existing file if any
	if l.file != nil {
		if l.writer != nil {
			_ = l.writer.Flush()
		}
		_ = l.file.Sync()
		_ = l.file.Close()
	}

	// Open new file for today
	today := time.Now().UTC().Format("2006-01-02")
	filename := filepath.Join(l.config.Dir, today+".jsonl")

	f, err := os.OpenFile(filename, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0644)
	if err != nil {
		return fmt.Errorf("open %s: %w", filename, err)
	}

	l.file = f
	l.writer = bufio.NewWriter(f)
	l.currentDate = today
	l.currentFilePath = filename

	return nil
}

// CurrentFile returns the path to the current audit file.
// The path is preserved even after Close() for testing purposes.
func (l *Logger) CurrentFile() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.currentFilePath
}

// Pending returns the number of records waiting to be written.
// Useful for monitoring buffer pressure.
func (l *Logger) Pending() int {
	return len(l.records)
}

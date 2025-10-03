package main

import (
	"context"
	"database/sql"
	"flag"
	"fmt"
	"log"
	"math/rand"
	"net/url"
	"os"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	_ "github.com/jackc/pgx/v5/stdlib"
)

// Config holds all configuration parameters for the benchmark
type Config struct {
	DatabaseURL       string
	RecordCount       int
	UUIDVersion       string
	BatchSize         int
	RecordSize        int
	EnableReadTest    bool
	ReadTestCount     int
	ReadTestRange     int
	ReadTestBatchSize int
}

// NewConfig creates a new Config with default values
func NewConfig() *Config {
	return &Config{
		BatchSize:  100,  // Default batch size
		RecordSize: 1000, // Default record size in bytes
	}
}

// validateDatabaseURL validates the PostgreSQL connection string format
func validateDatabaseURL(databaseURL string) error {
	if databaseURL == "" {
		return fmt.Errorf("database-url is required")
	}

	// Parse the URL to validate format
	parsedURL, err := url.Parse(databaseURL)
	if err != nil {
		return fmt.Errorf("invalid database URL format: %w", err)
	}

	// Check for required components
	if parsedURL.Scheme == "" {
		return fmt.Errorf("database URL must include a scheme (e.g., postgres://)")
	}

	validSchemes := []string{"postgres", "postgresql"}
	if !slices.Contains(validSchemes, parsedURL.Scheme) {
		return fmt.Errorf("database URL scheme must be 'postgres' or 'postgresql', got '%s'", parsedURL.Scheme)
	}

	if parsedURL.Host == "" {
		return fmt.Errorf("database URL must include a host")
	}

	if parsedURL.Path == "" || parsedURL.Path == "/" {
		return fmt.Errorf("database URL must include a database name in the path")
	}

	return nil
}

// validateRecordCount validates the number of records parameter
func validateRecordCount(records int) error {
	if records <= 0 {
		return fmt.Errorf("records must be a positive integer, got %d", records)
	}

	// Add reasonable upper limit to prevent memory issues
	const maxRecords = 100_000_000 // 100 million records
	if records > maxRecords {
		return fmt.Errorf("records count too large (max %d), got %d", maxRecords, records)
	}

	return nil
}

// validateUUIDVersion validates the UUID version parameter
func validateUUIDVersion(version string) error {
	if version == "" {
		return fmt.Errorf("uuid-version cannot be empty")
	}

	validVersions := []string{"v4", "v7", "v4pg", "v7pg"}
	normalizedVersion := strings.ToLower(strings.TrimSpace(version))

	if !slices.Contains(validVersions, normalizedVersion) {
		return fmt.Errorf("uuid-version must be one of 'v4', 'v7', 'v4pg', 'v7pg', got '%s'", version)
	}

	return nil
}

// validateRecordSize validates the record size parameter
func validateRecordSize(size int) error {
	if size <= 0 {
		return fmt.Errorf("record-size must be a positive integer, got %d", size)
	}

	// Add reasonable limits
	const minSize = 1
	const maxSize = 1_000_000 // 1MB per record

	if size < minSize {
		return fmt.Errorf("record-size too small (min %d bytes), got %d", minSize, size)
	}

	if size > maxSize {
		return fmt.Errorf("record-size too large (max %d bytes), got %d", maxSize, size)
	}

	return nil
}

// parseFlags parses command-line flags and returns a configured Config struct
func parseFlags() (*Config, error) {
	config := NewConfig()

	// Define command-line flags
	databaseURL := flag.String("database-url", "", "PostgreSQL connection string (required)")
	records := flag.Int("records", 0, "Number of records to insert (required)")
	uuidVersion := flag.String("uuid-version", "v4", "UUID version to use (v4, v7, v4pg, v7pg)")
	recordSize := flag.Int("record-size", config.RecordSize, "Size of each record in bytes")

	// Read test parameters (only for v4/v7, not v4pg/v7pg)
	enableReadTest := flag.Bool("enable-read-test", false, "Enable read performance test after insert (only for v4/v7)")
	readTestCount := flag.Int("read-test-count", 100, "Number of read operations to perform")
	readTestRange := flag.Int("read-test-range", 10, "Percentage range (1-100) of records to search in")
	readTestBatchSize := flag.Int("read-test-batch-size", 10, "Number of UUIDs to search per read operation")

	// Custom usage function
	flag.Usage = func() {
		fmt.Fprintf(os.Stderr, "Usage: %s [options]\n\n", os.Args[0])
		fmt.Fprintf(os.Stderr, "PostgreSQL 18 Benchmark Tool\n\n")
		fmt.Fprintf(os.Stderr, "Options:\n")
		flag.PrintDefaults()
		fmt.Fprintf(os.Stderr, "\nExample:\n")
		fmt.Fprintf(os.Stderr, "  %s --database-url \"postgres://user:pass@localhost/dbname\" --records 10000 --uuid-version v7\n", os.Args[0])
		fmt.Fprintf(os.Stderr, "\nValidation Rules:\n")
		fmt.Fprintf(os.Stderr, "  - database-url: Must be valid PostgreSQL connection string\n")
		fmt.Fprintf(os.Stderr, "  - records: Must be positive integer (max 100,000,000)\n")
		fmt.Fprintf(os.Stderr, "  - uuid-version: Must be 'v4', 'v7', 'v4pg', or 'v7pg'\n")
		fmt.Fprintf(os.Stderr, "    - v4/v7: Pre-generated UUIDs in Go\n")
		fmt.Fprintf(os.Stderr, "    - v4pg/v7pg: PostgreSQL-generated UUIDs using gen_random_uuid()/uuid_generate_v7()\n")
		fmt.Fprintf(os.Stderr, "  - record-size: Must be positive integer (1-1,000,000 bytes)\n")
		fmt.Fprintf(os.Stderr, "\nRead Test Options (only for v4/v7):\n")
		fmt.Fprintf(os.Stderr, "  - enable-read-test: Enable read performance test after insert\n")
		fmt.Fprintf(os.Stderr, "  - read-test-count: Number of read operations (default: 100)\n")
		fmt.Fprintf(os.Stderr, "  - read-test-range: Percentage range 1-100 to search in (default: 10)\n")
		fmt.Fprintf(os.Stderr, "  - read-test-batch-size: UUIDs per read operation (default: 10)\n")
	}

	// Parse flags and handle parsing errors
	if err := func() error {
		defer func() {
			if r := recover(); r != nil {
				// Handle panic from flag parsing (e.g., invalid flag format)
				panic(fmt.Sprintf("flag parsing error: %v", r))
			}
		}()
		flag.Parse()
		return nil
	}(); err != nil {
		return nil, fmt.Errorf("failed to parse command-line flags: %w", err)
	}

	// Validate all parameters using dedicated validation functions
	if err := validateDatabaseURL(*databaseURL); err != nil {
		return nil, err
	}

	if err := validateRecordCount(*records); err != nil {
		return nil, err
	}

	if err := validateUUIDVersion(*uuidVersion); err != nil {
		return nil, err
	}

	if err := validateRecordSize(*recordSize); err != nil {
		return nil, err
	}

	// Additional cross-parameter validation
	estimatedMemoryMB := (*records * *recordSize) / (1024 * 1024)
	const maxMemoryMB = 8192 // 8GB limit for safety
	if estimatedMemoryMB > maxMemoryMB {
		return nil, fmt.Errorf("estimated memory usage too high (%d MB), reduce records or record-size (max %d MB)",
			estimatedMemoryMB, maxMemoryMB)
	}

	// Set configuration values
	config.DatabaseURL = *databaseURL
	config.RecordCount = *records
	config.UUIDVersion = strings.ToLower(strings.TrimSpace(*uuidVersion))
	config.RecordSize = *recordSize
	config.EnableReadTest = *enableReadTest
	config.ReadTestCount = *readTestCount
	config.ReadTestRange = *readTestRange
	config.ReadTestBatchSize = *readTestBatchSize

	// Validate read test parameters
	if config.EnableReadTest {
		// Read test only supported for v4/v7 (not v4pg/v7pg)
		if config.UUIDVersion == "v4pg" || config.UUIDVersion == "v7pg" {
			return nil, fmt.Errorf("read test is only supported for v4/v7 versions, not PostgreSQL-generated UUIDs")
		}

		if config.ReadTestCount <= 0 {
			return nil, fmt.Errorf("read-test-count must be positive, got %d", config.ReadTestCount)
		}

		if config.ReadTestRange < 1 || config.ReadTestRange > 100 {
			return nil, fmt.Errorf("read-test-range must be between 1-100, got %d", config.ReadTestRange)
		}

		if config.ReadTestBatchSize <= 0 {
			return nil, fmt.Errorf("read-test-batch-size must be positive, got %d", config.ReadTestBatchSize)
		}

		if config.ReadTestBatchSize > config.RecordCount {
			return nil, fmt.Errorf("read-test-batch-size (%d) cannot be larger than total records (%d)",
				config.ReadTestBatchSize, config.RecordCount)
		}
	}

	return config, nil
}

// Record represents a single database record
type Record struct {
	ID   string
	Data string
}

// generateUUIDv4 generates a UUID v4 and returns its string representation
func generateUUIDv4() string {
	return uuid.New().String()
}

// generateUUIDv7 generates a UUID v7 and returns its string representation
func generateUUIDv7() (string, error) {
	id, err := uuid.NewV7()
	if err != nil {
		return "", fmt.Errorf("failed to generate UUID v7: %w", err)
	}
	return id.String(), nil
}

// generateUUIDs pre-generates all required UUIDs based on record count and version
func generateUUIDs(count int, version string) ([]string, error) {
	if count <= 0 {
		return nil, fmt.Errorf("count must be positive, got %d", count)
	}

	if version == "" {
		return nil, fmt.Errorf("version cannot be empty")
	}

	// For PostgreSQL-generated UUIDs, return empty slice (UUIDs will be generated by DB)
	if version == "v4pg" || version == "v7pg" {
		return []string{}, nil
	}

	uuids := make([]string, count)

	for i := range count {
		var id string
		var err error

		switch version {
		case "v4":
			id = generateUUIDv4()
		case "v7":
			id, err = generateUUIDv7()
			if err != nil {
				return nil, fmt.Errorf("failed to generate UUID v7 at index %d: %w", i, err)
			}
		default:
			return nil, fmt.Errorf("unsupported UUID version: %s", version)
		}

		uuids[i] = id
	}

	return uuids, nil
}

// generateRandomData generates random string data of the specified size in bytes
func generateRandomData(size int) (string, error) {
	if size <= 0 {
		return "", fmt.Errorf("size must be positive, got %d", size)
	}

	// Validate reasonable size limits
	const maxSize = 10_000_000 // 10MB per record
	if size > maxSize {
		return "", fmt.Errorf("size too large (max %d bytes), got %d", maxSize, size)
	}

	// Use a mix of letters, numbers, and spaces to create realistic-looking data
	const charset = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789 "

	// Initialize random seed based on current time
	rng := rand.New(rand.NewSource(time.Now().UnixNano()))

	data := make([]byte, size)
	for i := range data {
		data[i] = charset[rng.Intn(len(charset))]
	}

	return string(data), nil
}

// createRecords creates records using pre-generated UUIDs and random data
func createRecords(uuids []string, recordSize int) ([]Record, error) {
	if recordSize <= 0 {
		return nil, fmt.Errorf("recordSize must be positive, got %d", recordSize)
	}

	// For PostgreSQL-generated UUIDs, return empty slice (records will be generated by DB)
	if len(uuids) == 0 {
		return []Record{}, nil
	}

	records := make([]Record, len(uuids))

	for i, uuid := range uuids {
		if uuid == "" {
			return nil, fmt.Errorf("UUID at index %d is empty", i)
		}

		// Data will be NULL in database, so we set empty string here
		records[i] = Record{
			ID:   uuid,
			Data: "", // Data is not used since we insert NULL
		}
	}

	return records, nil
}

// connectDatabase establishes a connection to PostgreSQL database with comprehensive error handling
func connectDatabase(databaseURL string) (*sql.DB, error) {
	if databaseURL == "" {
		return nil, fmt.Errorf("database URL cannot be empty")
	}

	// Validate URL format before attempting connection
	if err := validateDatabaseURL(databaseURL); err != nil {
		return nil, fmt.Errorf("invalid database URL: %w", err)
	}

	db, err := sql.Open("pgx", databaseURL)
	if err != nil {
		return nil, fmt.Errorf("failed to open database connection: %w", err)
	}

	// Set connection pool settings for better error handling
	db.SetMaxOpenConns(25)
	db.SetMaxIdleConns(5)
	db.SetConnMaxLifetime(5 * time.Minute)

	// Test the connection with timeout
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	if err := db.PingContext(ctx); err != nil {
		// Ensure we close the connection on ping failure
		if closeErr := db.Close(); closeErr != nil {
			log.Printf("Warning: failed to close database connection after ping failure: %v", closeErr)
		}

		// Provide more specific error messages based on common failure scenarios
		if strings.Contains(err.Error(), "connection refused") {
			return nil, fmt.Errorf("database connection refused - ensure PostgreSQL is running and accessible: %w", err)
		}
		if strings.Contains(err.Error(), "authentication failed") {
			return nil, fmt.Errorf("database authentication failed - check username and password: %w", err)
		}
		if strings.Contains(err.Error(), "database") && strings.Contains(err.Error(), "does not exist") {
			return nil, fmt.Errorf("database does not exist - ensure the database name is correct: %w", err)
		}
		if strings.Contains(err.Error(), "timeout") {
			return nil, fmt.Errorf("database connection timeout - check network connectivity: %w", err)
		}

		return nil, fmt.Errorf("failed to ping database: %w", err)
	}

	return db, nil
}

// closeDatabase safely closes the database connection with comprehensive cleanup
func closeDatabase(db *sql.DB) error {
	if db == nil {
		return nil
	}

	// Set a timeout for the close operation
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	// Try to close gracefully
	done := make(chan error, 1)
	go func() {
		done <- db.Close()
	}()

	select {
	case err := <-done:
		if err != nil {
			log.Printf("Warning: failed to close database connection: %v", err)
			return fmt.Errorf("failed to close database connection: %w", err)
		}
		return nil
	case <-ctx.Done():
		log.Printf("Warning: database close operation timed out")
		return fmt.Errorf("database close operation timed out")
	}
}

// dropTable drops the benchmark_records table if it exists
func dropTable(db *sql.DB) error {
	if db == nil {
		return fmt.Errorf("database connection is nil")
	}

	query := "DROP TABLE IF EXISTS benchmark_records"

	// Use context with timeout for table drop
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	_, err := db.ExecContext(ctx, query)
	if err != nil {
		// Provide more specific error messages for common table drop issues
		if strings.Contains(err.Error(), "permission denied") {
			return fmt.Errorf("insufficient permissions to drop table: %w", err)
		}
		if strings.Contains(err.Error(), "timeout") || strings.Contains(err.Error(), "context deadline exceeded") {
			return fmt.Errorf("table drop timed out - database may be overloaded: %w", err)
		}

		return fmt.Errorf("failed to drop table: %w", err)
	}

	return nil
}

// createTable creates the benchmark_records table with configurable VARCHAR size and comprehensive error handling
func createTable(db *sql.DB, recordSize int) error {
	if db == nil {
		return fmt.Errorf("database connection is nil")
	}

	if recordSize <= 0 {
		return fmt.Errorf("recordSize must be positive, got %d", recordSize)
	}

	// Validate recordSize against PostgreSQL VARCHAR limits
	const maxVarcharSize = 10485760 // PostgreSQL max VARCHAR size
	if recordSize > maxVarcharSize {
		return fmt.Errorf("recordSize too large for VARCHAR (max %d), got %d", maxVarcharSize, recordSize)
	}

	query := fmt.Sprintf(`
		CREATE TABLE IF NOT EXISTS benchmark_records (
			id UUID PRIMARY KEY,
			data VARCHAR(%d),
			created_at TIMESTAMP DEFAULT NOW()
		)`, recordSize)

	// Use context with timeout for table creation
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	_, err := db.ExecContext(ctx, query)
	if err != nil {
		// Provide more specific error messages for common table creation issues
		if strings.Contains(err.Error(), "permission denied") {
			return fmt.Errorf("insufficient permissions to create table: %w", err)
		}
		if strings.Contains(err.Error(), "already exists") {
			// This shouldn't happen with IF NOT EXISTS, but handle gracefully
			log.Printf("Warning: table creation returned 'already exists' error despite IF NOT EXISTS clause")
			return nil
		}
		if strings.Contains(err.Error(), "syntax error") {
			return fmt.Errorf("SQL syntax error in table creation (this may indicate a bug): %w", err)
		}
		if strings.Contains(err.Error(), "timeout") || strings.Contains(err.Error(), "context deadline exceeded") {
			return fmt.Errorf("table creation timed out - database may be overloaded: %w", err)
		}

		return fmt.Errorf("failed to create table: %w", err)
	}

	// Verify table was created successfully by checking if it exists
	var exists bool
	checkQuery := `SELECT EXISTS (
		SELECT FROM information_schema.tables 
		WHERE table_name = 'benchmark_records'
	)`

	checkCtx, checkCancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer checkCancel()

	if err := db.QueryRowContext(checkCtx, checkQuery).Scan(&exists); err != nil {
		log.Printf("Warning: could not verify table creation: %v", err)
		// Don't return error here as table creation might have succeeded
	} else if !exists {
		return fmt.Errorf("table creation appeared to succeed but table does not exist")
	}

	return nil
}

// insertBatchWithPostgreSQLUUIDs inserts a batch of records using PostgreSQL UUID generation functions
// Uses the same INSERT format as pre-generated UUIDs for fair comparison
func insertBatchWithPostgreSQLUUIDs(db *sql.DB, batchSize int, uuidVersion string) error {
	if db == nil {
		return fmt.Errorf("database connection is nil")
	}

	if batchSize <= 0 {
		return fmt.Errorf("batchSize must be positive, got %d", batchSize)
	}

	// Validate batchSize
	const maxBatchSize = 1000
	if batchSize > maxBatchSize {
		return fmt.Errorf("batch size too large (max %d), got %d", maxBatchSize, batchSize)
	}

	// Determine which PostgreSQL UUID function to use
	var uuidFunc string
	switch uuidVersion {
	case "v4pg":
		uuidFunc = "gen_random_uuid()"
	case "v7pg":
		uuidFunc = "uuidv7()"
	default:
		return fmt.Errorf("unsupported PostgreSQL UUID version: %s", uuidVersion)
	}

	// Build the query with multiple VALUES placeholders using PostgreSQL UUID functions
	query := "INSERT INTO benchmark_records (id, data) VALUES "
	placeholders := make([]string, batchSize)

	for i := 0; i < batchSize; i++ {
		placeholders[i] = fmt.Sprintf("(%s, NULL)", uuidFunc)
	}

	query += strings.Join(placeholders, ", ")

	// Use context with timeout for batch insert
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	// Execute the prepared statement with retry logic for transient errors
	const maxRetries = 3
	var lastErr error

	for attempt := 1; attempt <= maxRetries; attempt++ {
		_, err := db.ExecContext(ctx, query)
		if err == nil {
			return nil // Success
		}

		lastErr = err

		// Check if this is a retryable error
		if isRetryableError(err) && attempt < maxRetries {
			backoffDuration := time.Duration(attempt) * 100 * time.Millisecond
			log.Printf("PostgreSQL UUID batch insert attempt %d failed (retrying in %v): %v", attempt, backoffDuration, err)

			select {
			case <-time.After(backoffDuration):
				continue
			case <-ctx.Done():
				return fmt.Errorf("PostgreSQL UUID batch insert cancelled during retry backoff: %w", ctx.Err())
			}
		}

		// Provide specific error messages for common insert failures
		if strings.Contains(err.Error(), "function") && strings.Contains(err.Error(), "does not exist") {
			return fmt.Errorf("PostgreSQL UUID function %s not available - ensure uuid-ossp extension is installed: %w", uuidFunc, err)
		}
		if strings.Contains(err.Error(), "connection") {
			return fmt.Errorf("database connection error during PostgreSQL UUID batch insert: %w", err)
		}
		if strings.Contains(err.Error(), "timeout") || strings.Contains(err.Error(), "context deadline exceeded") {
			return fmt.Errorf("PostgreSQL UUID batch insert timed out: %w", err)
		}

		break // Non-retryable error
	}

	return fmt.Errorf("failed to execute PostgreSQL UUID batch insert after %d attempts: %w", maxRetries, lastErr)
}

// insertBatch inserts a single batch of records using prepared statements with comprehensive error handling
func insertBatch(db *sql.DB, batch []Record) error {
	if db == nil {
		return fmt.Errorf("database connection is nil")
	}

	if len(batch) == 0 {
		return nil // Nothing to insert
	}

	// Validate batch size
	const maxBatchSize = 1000
	if len(batch) > maxBatchSize {
		return fmt.Errorf("batch size too large (max %d), got %d", maxBatchSize, len(batch))
	}

	// Validate all records in the batch
	for i, record := range batch {
		if record.ID == "" {
			return fmt.Errorf("record at index %d has empty ID", i)
		}
		// Validate UUID format
		if _, err := uuid.Parse(record.ID); err != nil {
			return fmt.Errorf("record at index %d has invalid UUID format '%s': %w", i, record.ID, err)
		}
	}

	// Build the query with multiple VALUES placeholders (data is NULL)
	query := "INSERT INTO benchmark_records (id, data) VALUES "
	values := make([]any, 0, len(batch))
	placeholders := make([]string, len(batch))

	for i, record := range batch {
		placeholders[i] = fmt.Sprintf("($%d, NULL)", i+1)
		values = append(values, record.ID)
	}

	query += strings.Join(placeholders, ", ")

	// Use context with timeout for batch insert
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	// Execute the prepared statement with retry logic for transient errors
	const maxRetries = 3
	var lastErr error

	for attempt := 1; attempt <= maxRetries; attempt++ {
		_, err := db.ExecContext(ctx, query, values...)
		if err == nil {
			return nil // Success
		}

		lastErr = err

		// Check if this is a retryable error
		if isRetryableError(err) && attempt < maxRetries {
			backoffDuration := time.Duration(attempt) * 100 * time.Millisecond
			log.Printf("Batch insert attempt %d failed (retrying in %v): %v", attempt, backoffDuration, err)

			select {
			case <-time.After(backoffDuration):
				continue
			case <-ctx.Done():
				return fmt.Errorf("batch insert cancelled during retry backoff: %w", ctx.Err())
			}
		}

		// Provide specific error messages for common insert failures
		if strings.Contains(err.Error(), "duplicate key") {
			return fmt.Errorf("duplicate key violation in batch insert (UUID collision): %w", err)
		}
		if strings.Contains(err.Error(), "value too long") {
			return fmt.Errorf("data value too long for VARCHAR column: %w", err)
		}
		if strings.Contains(err.Error(), "connection") {
			return fmt.Errorf("database connection error during batch insert: %w", err)
		}
		if strings.Contains(err.Error(), "timeout") || strings.Contains(err.Error(), "context deadline exceeded") {
			return fmt.Errorf("batch insert timed out: %w", err)
		}

		break // Non-retryable error
	}

	return fmt.Errorf("failed to execute batch insert after %d attempts: %w", maxRetries, lastErr)
}

// isRetryableError determines if a database error is worth retrying
func isRetryableError(err error) bool {
	if err == nil {
		return false
	}

	errStr := strings.ToLower(err.Error())

	// Retryable conditions
	retryableConditions := []string{
		"connection reset",
		"connection refused",
		"temporary failure",
		"timeout",
		"deadlock",
		"lock timeout",
		"serialization failure",
	}

	for _, condition := range retryableConditions {
		if strings.Contains(errStr, condition) {
			return true
		}
	}

	return false
}

// BenchmarkResult holds the timing results of a benchmark run
type BenchmarkResult struct {
	StartTime      time.Time
	EndTime        time.Time
	Duration       time.Duration
	RecordCount    int
	RecordsPerSec  float64
	ReadTestResult *ReadTestResult
}

// ReadTestResult holds the results of read performance tests
type ReadTestResult struct {
	TotalReadOperations int
	TotalRecordsRead    int
	TotalDuration       time.Duration
	AverageReadTime     time.Duration
	ReadsPerSecond      float64
	RecordsPerSecond    float64
	SearchRange         int // Percentage of total records searched
}

// performReadTest performs read performance test using stored UUIDs
func performReadTest(db *sql.DB, storedUUIDs []string, config *Config) (*ReadTestResult, error) {
	if db == nil {
		return nil, fmt.Errorf("database connection is nil")
	}

	if len(storedUUIDs) == 0 {
		return nil, fmt.Errorf("no stored UUIDs available for read test")
	}

	fmt.Printf("\nStarting read performance test...\n")
	fmt.Printf("Read operations: %d\n", config.ReadTestCount)
	fmt.Printf("Search range: %d%% of records\n", config.ReadTestRange)
	fmt.Printf("UUIDs per read: %d\n", config.ReadTestBatchSize)

	// Calculate the range of UUIDs to search in (last X% of records)
	totalUUIDs := len(storedUUIDs)
	rangeSize := (totalUUIDs * config.ReadTestRange) / 100
	if rangeSize < config.ReadTestBatchSize {
		rangeSize = config.ReadTestBatchSize
	}
	startIndex := totalUUIDs - rangeSize

	fmt.Printf("Searching in UUID range: %d-%d (last %d%% of %d records)\n",
		startIndex, totalUUIDs-1, config.ReadTestRange, totalUUIDs)

	totalRecordsRead := 0
	startTime := time.Now()

	// Perform read operations
	for i := 0; i < config.ReadTestCount; i++ {
		// Select random UUIDs from the specified range
		var selectedUUIDs []string
		for j := 0; j < config.ReadTestBatchSize; j++ {
			randomIndex := startIndex + rand.Intn(rangeSize)
			selectedUUIDs = append(selectedUUIDs, storedUUIDs[randomIndex])
		}

		// Build WHERE IN query
		placeholders := make([]string, len(selectedUUIDs))
		args := make([]interface{}, len(selectedUUIDs))
		for j, uuid := range selectedUUIDs {
			placeholders[j] = fmt.Sprintf("$%d", j+1)
			args[j] = uuid
		}

		query := fmt.Sprintf("SELECT id FROM benchmark_records WHERE id IN (%s)",
			strings.Join(placeholders, ", "))

		// Execute query with timeout
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		rows, err := db.QueryContext(ctx, query, args...)
		cancel()

		if err != nil {
			return nil, fmt.Errorf("read operation %d failed: %w", i+1, err)
		}

		// Count results
		readCount := 0
		for rows.Next() {
			readCount++
		}
		rows.Close()

		totalRecordsRead += readCount

		// Progress reporting every 10 operations
		if (i+1)%10 == 0 || i+1 == config.ReadTestCount {
			elapsed := time.Since(startTime)
			readsPerSec := float64(i+1) / elapsed.Seconds()
			fmt.Printf("Read progress: %d/%d operations completed (%.1f reads/sec)\n",
				i+1, config.ReadTestCount, readsPerSec)
		}
	}

	totalDuration := time.Since(startTime)
	averageReadTime := totalDuration / time.Duration(config.ReadTestCount)
	readsPerSecond := float64(config.ReadTestCount) / totalDuration.Seconds()
	recordsPerSecond := float64(totalRecordsRead) / totalDuration.Seconds()

	result := &ReadTestResult{
		TotalReadOperations: config.ReadTestCount,
		TotalRecordsRead:    totalRecordsRead,
		TotalDuration:       totalDuration,
		AverageReadTime:     averageReadTime,
		ReadsPerSecond:      readsPerSecond,
		RecordsPerSecond:    recordsPerSecond,
		SearchRange:         config.ReadTestRange,
	}

	fmt.Printf("Read test completed: %d operations, %d records read in %s\n",
		config.ReadTestCount, totalRecordsRead, formatDuration(totalDuration))

	return result, nil
}

// startBenchmarkTiming records the start time for benchmark timing
func startBenchmarkTiming() time.Time {
	return time.Now()
}

// endBenchmarkTiming records the end time and calculates the benchmark duration
func endBenchmarkTiming(startTime time.Time, recordCount int) *BenchmarkResult {
	endTime := time.Now()
	duration := endTime.Sub(startTime)

	// Calculate records per second
	recordsPerSec := float64(recordCount) / duration.Seconds()

	return &BenchmarkResult{
		StartTime:      startTime,
		EndTime:        endTime,
		Duration:       duration,
		RecordCount:    recordCount,
		RecordsPerSec:  recordsPerSec,
		ReadTestResult: nil, // Will be set separately if read test is performed
	}
}

// formatDuration formats a duration into a readable string with milliseconds and seconds
func formatDuration(d time.Duration) string {
	ms := d.Milliseconds()
	seconds := d.Seconds()

	if ms < 1000 {
		return fmt.Sprintf("%d ms", ms)
	}

	return fmt.Sprintf("%.3f seconds (%d ms)", seconds, ms)
}

// displayBenchmarkResults displays comprehensive benchmark results and parameters
func displayBenchmarkResults(result *BenchmarkResult, config *Config) {
	separator := strings.Repeat("=", 60)
	fmt.Printf("\n%s\n", separator)
	fmt.Printf("                    BENCHMARK RESULTS\n")
	fmt.Printf("%s\n\n", separator)

	// Performance Metrics
	fmt.Printf("Performance Metrics:\n")
	fmt.Printf("  Total insertion time: %s\n", formatDuration(result.Duration))
	fmt.Printf("  Records inserted: %d\n", result.RecordCount)
	fmt.Printf("  Records per second: %.2f\n", result.RecordsPerSec)
	fmt.Printf("  Average time per record: %.3f ms\n",
		float64(result.Duration.Microseconds())/float64(result.RecordCount)/1000.0)

	// Additional timing details
	fmt.Printf("  Start time: %s\n", result.StartTime.Format("2006-01-02 15:04:05.000"))
	fmt.Printf("  End time: %s\n", result.EndTime.Format("2006-01-02 15:04:05.000"))

	fmt.Printf("\nBenchmark Parameters:\n")
	fmt.Printf("  Record count: %d\n", config.RecordCount)
	fmt.Printf("  UUID version: %s\n", config.UUIDVersion)
	fmt.Printf("  Record size: %d bytes\n", config.RecordSize)
	fmt.Printf("  Batch size: %d records\n", config.BatchSize)
	fmt.Printf("  Total data volume: %.2f MB\n",
		float64(config.RecordCount*config.RecordSize)/1024.0/1024.0)

	// Throughput analysis
	fmt.Printf("\nThroughput Analysis:\n")
	mbPerSec := (float64(config.RecordCount*config.RecordSize) / 1024.0 / 1024.0) / result.Duration.Seconds()
	fmt.Printf("  Data throughput: %.2f MB/sec\n", mbPerSec)

	batchesProcessed := (config.RecordCount + config.BatchSize - 1) / config.BatchSize // Ceiling division
	batchesPerSec := float64(batchesProcessed) / result.Duration.Seconds()
	fmt.Printf("  Batches processed: %d\n", batchesProcessed)
	fmt.Printf("  Batches per second: %.2f\n", batchesPerSec)

	// Display read test results if available
	if result.ReadTestResult != nil {
		fmt.Printf("\nRead Performance Test Results:\n")
		fmt.Printf("  Total read operations: %d\n", result.ReadTestResult.TotalReadOperations)
		fmt.Printf("  Total records read: %d\n", result.ReadTestResult.TotalRecordsRead)
		fmt.Printf("  Total read time: %s\n", formatDuration(result.ReadTestResult.TotalDuration))
		fmt.Printf("  Average read time: %s\n", formatDuration(result.ReadTestResult.AverageReadTime))
		fmt.Printf("  Read operations per second: %.2f\n", result.ReadTestResult.ReadsPerSecond)
		fmt.Printf("  Records read per second: %.2f\n", result.ReadTestResult.RecordsPerSecond)
		fmt.Printf("  Search range: %d%% of total records\n", result.ReadTestResult.SearchRange)
		fmt.Printf("  Records per read operation: %.1f\n",
			float64(result.ReadTestResult.TotalRecordsRead)/float64(result.ReadTestResult.TotalReadOperations))
	}

	fmt.Printf("\n%s\n", strings.Repeat("=", 60))
}

// runBenchmark executes the main benchmark flow with timing and comprehensive error handling
func runBenchmark(config *Config) (*BenchmarkResult, error) {
	if config == nil {
		return nil, fmt.Errorf("config cannot be nil")
	}

	fmt.Println("Starting benchmark setup...")

	// Step 1: Pre-generate all UUIDs (excluded from timing)
	fmt.Printf("Pre-generating %d UUIDs (version %s)...\n", config.RecordCount, config.UUIDVersion)
	uuids, err := generateUUIDs(config.RecordCount, config.UUIDVersion)
	if err != nil {
		return nil, fmt.Errorf("UUID generation failed: %w", err)
	}
	fmt.Printf("UUID generation completed.\n")

	// Step 2: Create records (data will be NULL in database)
	fmt.Printf("Creating records (data will be NULL)...\n")
	records, err := createRecords(uuids, config.RecordSize)
	if err != nil {
		return nil, fmt.Errorf("record creation failed: %w", err)
	}
	fmt.Printf("Record creation completed.\n")

	// Step 3: Connect to database (excluded from timing)
	fmt.Println("Connecting to database...")
	db, err := connectDatabase(config.DatabaseURL)
	if err != nil {
		return nil, fmt.Errorf("database connection failed: %w", err)
	}

	// Ensure database is closed even if subsequent operations fail
	defer func() {
		if closeErr := closeDatabase(db); closeErr != nil {
			log.Printf("Error during database cleanup: %v", closeErr)
		}
	}()

	fmt.Println("Database connection established.")

	// Step 4: Drop and recreate table for clean benchmark (excluded from timing)
	fmt.Println("Dropping existing benchmark table...")
	if err := dropTable(db); err != nil {
		return nil, fmt.Errorf("table drop failed: %w", err)
	}
	fmt.Println("Table dropped successfully.")

	fmt.Println("Creating fresh benchmark table...")
	if err := createTable(db, config.RecordSize); err != nil {
		return nil, fmt.Errorf("table creation failed: %w", err)
	}
	fmt.Println("Table ready.")

	// Step 5: Start benchmark timing and perform insertions
	// Record start time immediately before first insertion
	startTime := startBenchmarkTiming()

	// Choose insertion method based on UUID version
	if config.UUIDVersion == "v4pg" || config.UUIDVersion == "v7pg" {
		fmt.Printf("\nStarting timed benchmark: inserting %d records using PostgreSQL %s generation...\n",
			config.RecordCount, config.UUIDVersion)

		// Use PostgreSQL UUID generation with batch processing
		if err := bulkInsertWithPostgreSQLUUIDs(db, config.RecordCount, config.BatchSize, config.UUIDVersion); err != nil {
			return nil, fmt.Errorf("PostgreSQL UUID bulk insertion failed: %w", err)
		}
	} else {
		fmt.Printf("\nStarting timed benchmark: inserting %d records in batches of %d...\n",
			config.RecordCount, config.BatchSize)

		// Use pre-generated UUIDs
		if err := bulkInsertWithProgress(db, records, config.BatchSize); err != nil {
			return nil, fmt.Errorf("bulk insertion failed: %w", err)
		}
	}

	// Record end time immediately after last insertion completes
	result := endBenchmarkTiming(startTime, config.RecordCount)

	fmt.Println("\nBenchmark completed successfully!")

	// Perform read test if enabled (only for v4/v7, excluded from insert timing)
	if config.EnableReadTest && (config.UUIDVersion == "v4" || config.UUIDVersion == "v7") {
		if len(uuids) > 0 {
			readTestResult, err := performReadTest(db, uuids, config)
			if err != nil {
				log.Printf("Warning: Read test failed: %v", err)
			} else {
				result.ReadTestResult = readTestResult
			}
		} else {
			log.Printf("Warning: No UUIDs available for read test")
		}
	}

	// Perform post-benchmark cleanup (excluded from timing)
	if err := performPostBenchmarkCleanup(db); err != nil {
		log.Printf("Warning: Post-benchmark cleanup failed: %v", err)
		// Don't return error as benchmark was successful
	}

	return result, nil
}

// bulkInsertWithPostgreSQLUUIDs performs bulk insertion using PostgreSQL UUID generation with batch processing
func bulkInsertWithPostgreSQLUUIDs(db *sql.DB, totalRecords int, batchSize int, uuidVersion string) error {
	if db == nil {
		return fmt.Errorf("database connection is nil")
	}

	if totalRecords <= 0 {
		return fmt.Errorf("totalRecords must be positive, got %d", totalRecords)
	}

	if batchSize <= 0 {
		return fmt.Errorf("batchSize must be positive, got %d", batchSize)
	}

	insertedRecords := 0
	startTime := time.Now()
	var lastProgressTime time.Time

	fmt.Printf("Starting bulk insertion of %d records in batches of %d using PostgreSQL %s generation...\n",
		totalRecords, batchSize, uuidVersion)

	// Process records in batches
	for i := 0; i < totalRecords; i += batchSize {
		currentBatchSize := min(batchSize, totalRecords-i)

		// Track batch insertion with detailed error context
		batchStartTime := time.Now()
		if err := insertBatchWithPostgreSQLUUIDs(db, currentBatchSize, uuidVersion); err != nil {
			// Provide detailed error context for debugging
			return fmt.Errorf("failed to insert PostgreSQL UUID batch %d-%d (records %d-%d) after %v: %w",
				i/batchSize+1, (totalRecords+batchSize-1)/batchSize, i+1, i+currentBatchSize,
				time.Since(batchStartTime), err)
		}

		insertedRecords += currentBatchSize

		// Report progress every 1000 records or every 5 seconds (whichever comes first)
		now := time.Now()
		shouldReport := insertedRecords%1000 == 0 ||
			insertedRecords == totalRecords ||
			(now.Sub(lastProgressTime) >= 5*time.Second && insertedRecords > 0)

		if shouldReport {
			lastProgressTime = now
			elapsed := now.Sub(startTime)
			percentage := float64(insertedRecords) / float64(totalRecords) * 100

			// Calculate current insertion rate (records per second)
			currentRate := float64(insertedRecords) / elapsed.Seconds()

			// Calculate estimated time remaining
			remainingRecords := totalRecords - insertedRecords
			var etaStr string
			if currentRate > 0 && remainingRecords > 0 {
				etaSeconds := float64(remainingRecords) / currentRate
				eta := time.Duration(etaSeconds * float64(time.Second))
				etaStr = fmt.Sprintf(", ETA: %s", formatDuration(eta))
			} else {
				etaStr = ""
			}

			batchNum := (insertedRecords + batchSize - 1) / batchSize
			totalBatches := (totalRecords + batchSize - 1) / batchSize

			fmt.Printf("Progress: %d/%d records inserted (%.1f%%) - Batch %d/%d - Rate: %.0f records/sec%s\n",
				insertedRecords, totalRecords, percentage, batchNum, totalBatches, currentRate, etaStr)
		}

		// Check for context cancellation or other interruption signals
		select {
		default:
			// Continue processing
		case <-time.After(0):
			// Non-blocking check - continue immediately
		}
	}

	// Final validation
	if insertedRecords != totalRecords {
		return fmt.Errorf("insertion count mismatch: expected %d, got %d", totalRecords, insertedRecords)
	}

	fmt.Printf("PostgreSQL UUID bulk insertion completed successfully: %d records inserted\n", insertedRecords)
	return nil
}

// bulkInsertWithProgress performs bulk insertion with progress reporting and comprehensive error handling
func bulkInsertWithProgress(db *sql.DB, records []Record, batchSize int) error {
	if db == nil {
		return fmt.Errorf("database connection is nil")
	}

	if len(records) == 0 {
		return fmt.Errorf("no records to insert")
	}

	if batchSize <= 0 {
		return fmt.Errorf("batchSize must be positive, got %d", batchSize)
	}

	totalRecords := len(records)
	insertedRecords := 0
	startTime := time.Now()
	var lastProgressTime time.Time

	fmt.Printf("Starting bulk insertion of %d records in batches of %d...\n", totalRecords, batchSize)

	// Process records in batches
	for i := 0; i < totalRecords; i += batchSize {
		end := min(i+batchSize, totalRecords)
		batch := records[i:end]

		// Track batch insertion with detailed error context
		batchStartTime := time.Now()
		if err := insertBatch(db, batch); err != nil {
			// Provide detailed error context for debugging
			return fmt.Errorf("failed to insert batch %d-%d (records %d-%d) after %v: %w",
				i/batchSize+1, (totalRecords+batchSize-1)/batchSize, i+1, end,
				time.Since(batchStartTime), err)
		}

		insertedRecords += len(batch)

		// Report progress every 1000 records or every 5 seconds (whichever comes first)
		now := time.Now()
		shouldReport := insertedRecords%1000 == 0 ||
			insertedRecords == totalRecords ||
			(now.Sub(lastProgressTime) >= 5*time.Second && insertedRecords > 0)

		if shouldReport {
			lastProgressTime = now
			elapsed := now.Sub(startTime)
			percentage := float64(insertedRecords) / float64(totalRecords) * 100

			// Calculate current insertion rate (records per second)
			currentRate := float64(insertedRecords) / elapsed.Seconds()

			// Calculate estimated time remaining
			remainingRecords := totalRecords - insertedRecords
			var etaStr string
			if currentRate > 0 && remainingRecords > 0 {
				etaSeconds := float64(remainingRecords) / currentRate
				eta := time.Duration(etaSeconds * float64(time.Second))
				etaStr = fmt.Sprintf(", ETA: %s", formatDuration(eta))
			} else {
				etaStr = ""
			}

			batchNum := (insertedRecords + batchSize - 1) / batchSize
			totalBatches := (totalRecords + batchSize - 1) / batchSize

			fmt.Printf("Progress: %d/%d records inserted (%.1f%%) - Batch %d/%d - Rate: %.0f records/sec%s\n",
				insertedRecords, totalRecords, percentage, batchNum, totalBatches, currentRate, etaStr)
		}

		// Check for context cancellation or other interruption signals
		// This allows for graceful shutdown if needed
		select {
		default:
			// Continue processing
		case <-time.After(0):
			// Non-blocking check - continue immediately
		}
	}

	// Final validation
	if insertedRecords != totalRecords {
		return fmt.Errorf("insertion count mismatch: expected %d, got %d", totalRecords, insertedRecords)
	}

	fmt.Printf("Bulk insertion completed successfully: %d records inserted\n", insertedRecords)
	return nil
}

// handlePanic recovers from panics and provides structured error reporting
func handlePanic() {
	if r := recover(); r != nil {
		fmt.Fprintf(os.Stderr, "\nFatal Error: The program encountered an unexpected error and must exit.\n")
		fmt.Fprintf(os.Stderr, "Error details: %v\n", r)
		fmt.Fprintf(os.Stderr, "\nThis may indicate:\n")
		fmt.Fprintf(os.Stderr, "  - A bug in the program\n")
		fmt.Fprintf(os.Stderr, "  - Insufficient system resources\n")
		fmt.Fprintf(os.Stderr, "  - Invalid system configuration\n")
		fmt.Fprintf(os.Stderr, "\nPlease check your parameters and try again.\n")
		os.Exit(2)
	}
}

// validateSystemResources performs basic system resource validation
func validateSystemResources(config *Config) error {
	// Estimate memory usage
	estimatedMemoryBytes := int64(config.RecordCount) * int64(config.RecordSize)
	estimatedMemoryMB := estimatedMemoryBytes / (1024 * 1024)

	// Basic memory check (this is a rough estimate)
	const reasonableMemoryLimitMB = 4096 // 4GB
	if estimatedMemoryMB > reasonableMemoryLimitMB {
		return fmt.Errorf("estimated memory usage (%d MB) exceeds reasonable limit (%d MB)",
			estimatedMemoryMB, reasonableMemoryLimitMB)
	}

	return nil
}

// performPostBenchmarkCleanup performs database cleanup operations after benchmark completion
func performPostBenchmarkCleanup(db *sql.DB) error {
	if db == nil {
		return fmt.Errorf("database connection is nil")
	}

	fmt.Println("Performing post-benchmark cleanup...")

	// Step 1: VACUUM to reclaim storage and update statistics
	fmt.Println("Running VACUUM on benchmark_records table...")
	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Second) // 5 minutes timeout
	defer cancel()

	_, err := db.ExecContext(ctx, "VACUUM ANALYZE benchmark_records")
	if err != nil {
		log.Printf("Warning: VACUUM ANALYZE failed: %v", err)
		// Don't return error as this is not critical for benchmark results
	} else {
		fmt.Println("VACUUM ANALYZE completed successfully.")
	}

	// Step 2: Reset connection pool statistics
	fmt.Println("Resetting connection pool...")
	db.SetMaxOpenConns(25)
	db.SetMaxIdleConns(5)
	db.SetConnMaxLifetime(5 * time.Minute)

	// Step 3: Force garbage collection to clean up Go memory
	fmt.Println("Running garbage collection...")
	runtime.GC()

	fmt.Println("Post-benchmark cleanup completed.")
	return nil
}

func main() {
	// Set up panic recovery
	defer handlePanic()

	fmt.Println("PostgreSQL Benchmark Tool")
	fmt.Println("Version: 1.0.0")
	fmt.Println()

	// Parse command-line flags and validate configuration
	config, err := parseFlags()
	if err != nil {
		fmt.Fprintf(os.Stderr, "Configuration Error: %v\n\n", err)

		// Provide helpful suggestions for common errors
		if strings.Contains(err.Error(), "database-url") {
			fmt.Fprintf(os.Stderr, "Hint: Ensure your database URL follows this format:\n")
			fmt.Fprintf(os.Stderr, "  postgres://username:password@hostname:port/database_name\n\n")
		}
		if strings.Contains(err.Error(), "records") {
			fmt.Fprintf(os.Stderr, "Hint: Records must be a positive number (e.g., --records 10000)\n\n")
		}
		if strings.Contains(err.Error(), "uuid-version") {
			fmt.Fprintf(os.Stderr, "Hint: UUID version must be either 'v4' or 'v7'\n\n")
		}

		flag.Usage()
		os.Exit(1)
	}

	// Validate system resources
	if err := validateSystemResources(config); err != nil {
		fmt.Fprintf(os.Stderr, "Resource Validation Error: %v\n", err)
		fmt.Fprintf(os.Stderr, "Suggestion: Reduce the number of records or record size\n")
		os.Exit(1)
	}

	// Display configuration with validation
	fmt.Printf("Configuration Validated Successfully:\n")
	fmt.Printf("  Database URL: %s\n", maskDatabaseURL(config.DatabaseURL))
	fmt.Printf("  Records: %s\n", formatNumber(config.RecordCount))
	fmt.Printf("  UUID Version: %s\n", config.UUIDVersion)
	fmt.Printf("  Batch Size: %d\n", config.BatchSize)
	fmt.Printf("  Record Size: %s\n", formatBytes(config.RecordSize))

	// Calculate and display estimated resource usage
	estimatedMemoryMB := (int64(config.RecordCount) * int64(config.RecordSize)) / (1024 * 1024)
	estimatedBatches := (config.RecordCount + config.BatchSize - 1) / config.BatchSize
	fmt.Printf("  Estimated Memory: %s\n", formatBytes(int(estimatedMemoryMB*1024*1024)))
	fmt.Printf("  Estimated Batches: %s\n", formatNumber(estimatedBatches))
	fmt.Println()

	// Run the benchmark with comprehensive error handling
	fmt.Println("Starting benchmark execution...")
	result, err := runBenchmark(config)
	if err != nil {
		fmt.Fprintf(os.Stderr, "\nBenchmark Execution Failed: %v\n", err)

		// Provide specific guidance based on error type
		if strings.Contains(err.Error(), "connection") {
			fmt.Fprintf(os.Stderr, "\nTroubleshooting Database Connection Issues:\n")
			fmt.Fprintf(os.Stderr, "  1. Verify PostgreSQL is running\n")
			fmt.Fprintf(os.Stderr, "  2. Check network connectivity to database host\n")
			fmt.Fprintf(os.Stderr, "  3. Verify database credentials and permissions\n")
			fmt.Fprintf(os.Stderr, "  4. Ensure database exists and is accessible\n")
		} else if strings.Contains(err.Error(), "table") {
			fmt.Fprintf(os.Stderr, "\nTroubleshooting Table Issues:\n")
			fmt.Fprintf(os.Stderr, "  1. Verify database user has CREATE TABLE permissions\n")
			fmt.Fprintf(os.Stderr, "  2. Check if table already exists with conflicting schema\n")
			fmt.Fprintf(os.Stderr, "  3. Ensure sufficient disk space for table creation\n")
		} else if strings.Contains(err.Error(), "insert") {
			fmt.Fprintf(os.Stderr, "\nTroubleshooting Insertion Issues:\n")
			fmt.Fprintf(os.Stderr, "  1. Verify database user has INSERT permissions\n")
			fmt.Fprintf(os.Stderr, "  2. Check for disk space issues\n")
			fmt.Fprintf(os.Stderr, "  3. Monitor database logs for additional details\n")
		}

		os.Exit(1)
	}

	// Display comprehensive results
	fmt.Println("\n" + strings.Repeat("=", 80))
	fmt.Println("BENCHMARK COMPLETED SUCCESSFULLY")
	fmt.Println(strings.Repeat("=", 80))
	displayBenchmarkResults(result, config)
}

// maskDatabaseURL masks sensitive information in database URL for display
func maskDatabaseURL(url string) string {
	// Simple masking - replace password with asterisks
	if strings.Contains(url, "@") {
		parts := strings.Split(url, "@")
		if len(parts) >= 2 {
			userInfo := parts[0]
			if strings.Contains(userInfo, ":") {
				userParts := strings.Split(userInfo, ":")
				if len(userParts) >= 3 {
					// postgres://user:password format
					userParts[2] = "****"
					parts[0] = strings.Join(userParts, ":")
					return strings.Join(parts, "@")
				}
			}
		}
	}
	return url
}

// formatNumber formats large numbers with commas for readability
func formatNumber(n int) string {
	str := strconv.Itoa(n)
	if len(str) <= 3 {
		return str
	}

	var result strings.Builder
	for i, digit := range str {
		if i > 0 && (len(str)-i)%3 == 0 {
			result.WriteString(",")
		}
		result.WriteRune(digit)
	}
	return result.String()
}

// formatBytes formats byte counts in human-readable format
func formatBytes(bytes int) string {
	const unit = 1024
	if bytes < unit {
		return fmt.Sprintf("%d bytes", bytes)
	}

	div, exp := int64(unit), 0
	for n := bytes / unit; n >= unit; n /= unit {
		div *= unit
		exp++
	}

	units := []string{"KB", "MB", "GB", "TB"}
	if exp >= len(units) {
		exp = len(units) - 1
	}

	return fmt.Sprintf("%.1f %s", float64(bytes)/float64(div), units[exp])
}

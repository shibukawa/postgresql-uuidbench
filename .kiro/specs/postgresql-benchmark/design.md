# Design Document

## Overview

The PostgreSQL 18 benchmark program is a Go application that measures database insertion performance using realistic data patterns. The program pre-generates UUID keys to eliminate key generation as a performance bottleneck, performs bulk insertions in batches of 100 records, and provides precise timing measurements of the insertion process.

## Architecture

The application uses a simple single-file design for ease of deployment and maintenance:

```
main.go
├── CLI argument parsing and validation
├── Database connection management
├── UUID pre-generation (v4/v7)
├── Bulk insertion operations
├── Benchmark timing and execution
└── Results reporting
```

## Components and Interfaces

### Core Data Structures
```go
type Config struct {
    DatabaseURL   string
    RecordCount   int
    UUIDVersion   string // "v4" or "v7"
    BatchSize     int    // Fixed at 100
    RecordSize    int    // VARCHAR size, default 1000
}

type Record struct {
    ID   string
    Data string // VARCHAR data, configurable size
}
```

### Key Functions
- `parseFlags()` - Command-line argument parsing
- `generateUUIDs(count int, version string) []string` - Pre-generate UUIDs
- `createTable(db *sql.DB)` - Database schema setup
- `bulkInsert(db *sql.DB, records []Record)` - Batch insertion
- `runBenchmark()` - Main benchmark execution and timing

## Data Models

### Database Schema
```sql
CREATE TABLE IF NOT EXISTS benchmark_records (
    id UUID PRIMARY KEY,
    data VARCHAR(1000),
    created_at TIMESTAMP DEFAULT NOW()
);
```

### Record Generation
- Each record contains a pre-generated UUID and configurable VARCHAR data
- Data payload will be generated using random strings to match specified record size
- Data field is nullable to test different insertion patterns
- Records are structured to ensure consistent size across all insertions

## Error Handling

### Database Connection Errors
- Connection failures will be caught and reported with clear error messages
- The program will attempt to provide helpful suggestions for common connection issues
- All database resources will be properly cleaned up on connection failures

### Insertion Errors
- Batch insertion failures will be logged with specific error details
- The program will attempt to continue with remaining batches when possible
- Critical errors will cause graceful program termination with cleanup

### Configuration Errors
- Invalid command-line arguments will display usage information
- Missing required parameters will be clearly identified
- Invalid UUID version specifications will be rejected with helpful messages

## Testing Strategy

### Unit Tests
- UUID generation functions will be tested for format correctness
- Configuration validation will be tested with various input combinations
- Database connection mocking will enable testing without actual PostgreSQL

### Integration Tests
- End-to-end benchmark execution with a test database
- Bulk insertion accuracy verification
- Timing measurement precision validation

### Performance Validation
- Verify that UUID pre-generation doesn't impact insertion timing
- Confirm that bulk insertions perform better than individual insertions
- Validate timing accuracy across different data volumes

## Implementation Details

### UUID Pre-generation Strategy
1. Calculate total number of UUIDs needed based on record count
2. Generate all UUIDs in memory before starting database operations
3. Use appropriate UUID library (github.com/google/uuid) for both v4 and v7 generation
4. Store UUIDs in a slice for efficient batch processing

### Bulk Insertion Approach
1. Process records in batches of exactly 100 records
2. Use PostgreSQL's COPY or prepared statement with multiple values
3. Handle partial batches (when total records % 100 != 0) appropriately
4. Implement transaction management for each batch

### Timing Measurement
1. Record start time immediately before first database insertion
2. Record end time immediately after last insertion completes
3. Calculate and display duration in milliseconds and seconds
4. Exclude setup time (connection, table creation, UUID generation) from benchmark timing

### Command-Line Interface
```bash
./postgresql-benchmark \
  --database-url "postgres://user:pass@localhost/dbname" \
  --records 10000 \
  --uuid-version v7 \
  --record-size 1000
```

### Progress Reporting
- Display progress every 1000 inserted records
- Show estimated time remaining based on current insertion rate
- Provide final summary with total time and records per second
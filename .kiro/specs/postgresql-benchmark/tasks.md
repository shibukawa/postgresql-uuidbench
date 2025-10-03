# Implementation Plan

- [x] 1. Set up Go project structure and dependencies

  - Initialize Go module with appropriate name
  - Add required dependencies: database/sql, pq (PostgreSQL driver), google/uuid
  - Create main.go file with basic structure
  - _Requirements: 1.1, 5.1_

- [x] 2. Implement configuration and command-line parsing

  - [x] 2.1 Define Config struct with all required fields

    - Create Config struct with DatabaseURL, RecordCount, UUIDVersion, BatchSize, RecordSize
    - Set default values for BatchSize (100) and RecordSize (1000)
    - _Requirements: 3.1, 3.2_

  - [x] 2.2 Implement command-line flag parsing
    - Use flag package to parse database-url, records, uuid-version, record-size options
    - Add validation for required parameters and valid UUID versions
    - Display usage information for invalid inputs
    - _Requirements: 3.1, 3.2, 3.3_

- [x] 3. Implement UUID generation functionality

  - [x] 3.1 Create UUID v4 generation function

    - Implement generateUUIDv4() function using google/uuid library
    - Return string representation of UUID v4
    - _Requirements: 2.1, 2.2_

  - [x] 3.2 Create UUID v7 generation function

    - Implement generateUUIDv7() function using google/uuid library
    - Return string representation of UUID v7
    - _Requirements: 2.1, 2.2_

  - [x] 3.3 Implement batch UUID pre-generation
    - Create generateUUIDs(count int, version string) []string function
    - Pre-generate all required UUIDs based on record count and version
    - Store UUIDs in slice for efficient batch processing
    - _Requirements: 2.1, 2.3_

- [x] 4. Implement database operations

  - [x] 4.1 Create database connection management

    - Implement database connection using pq driver
    - Add proper error handling for connection failures
    - Include connection cleanup functionality
    - _Requirements: 5.1, 5.3_

  - [x] 4.2 Implement table creation

    - Create benchmark_records table with UUID primary key and nullable VARCHAR data
    - Handle table already exists scenarios gracefully
    - Use configurable VARCHAR size based on record-size parameter
    - _Requirements: 1.1_

  - [x] 4.3 Implement bulk insertion functionality
    - Create bulkInsert function that accepts slice of Record structs
    - Use prepared statements with multiple VALUES for efficient bulk insertion
    - Process records in batches of exactly 100 records
    - Handle partial batches when total records % 100 != 0
    - _Requirements: 1.2, 5.2_

- [-] 5. Implement record generation and data creation

  - [x] 5.1 Create Record struct and data generation
    - Define Record struct with ID (string) and Data (string) fields
    - Implement generateRandomData(size int) function for VARCHAR content
    - Create records using pre-generated UUIDs and random data
    - _Requirements: 1.1, 2.3_

- [x] 6. Implement benchmark timing and execution

  - [x] 6.1 Create benchmark timing functionality

    - Record start time immediately before first database insertion
    - Record end time immediately after last insertion completes
    - Calculate duration excluding setup time (UUID generation, connection, table creation)
    - _Requirements: 4.1, 4.2, 4.3, 4.4_

  - [x] 6.2 Implement main benchmark execution flow
    - Coordinate UUID pre-generation, database setup, and timed insertions
    - Process records in batches and track progress
    - Handle errors gracefully with proper cleanup
    - _Requirements: 1.3, 5.2, 5.3_

- [x] 7. Implement results reporting and progress tracking

  - [x] 7.1 Create progress reporting during insertion

    - Display progress every 1000 inserted records
    - Show current insertion rate and estimated time remaining
    - _Requirements: 4.3_

  - [x] 7.2 Implement final results output
    - Display total insertion time in readable format (milliseconds and seconds)
    - Calculate and show records per second performance metric
    - Include summary of benchmark parameters (record count, UUID version, record size)
    - _Requirements: 4.3_

- [x] 8. Add comprehensive error handling and validation

  - Add input validation for all command-line parameters
  - Implement graceful error handling for all database operations
  - Add proper resource cleanup in error scenarios
  - _Requirements: 5.1, 5.2, 5.3, 5.4_

- [x] 9. Write unit tests for core functions
  - Test UUID generation functions for format correctness
  - Test configuration validation with various input combinations
  - Test record generation and data creation functions
  - _Requirements: 2.1, 2.2, 3.1, 3.2_

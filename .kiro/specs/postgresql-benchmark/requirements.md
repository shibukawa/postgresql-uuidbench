# Requirements Document

## Introduction

This feature implements a PostgreSQL 18 benchmark program written in Go that measures database insertion performance. The program will pre-generate UUID keys to avoid key generation bottlenecks, perform bulk insertions of 1000-byte records, and provide configurable options for data volume and UUID versions (v4/v7). The benchmark will measure and report the time taken from database insertion start to completion of the specified number of records.

## Requirements

### Requirement 1

**User Story:** As a database administrator, I want to benchmark PostgreSQL 18 insertion performance with realistic data sizes, so that I can evaluate database performance under load.

#### Acceptance Criteria

1. WHEN the program starts THEN the system SHALL create a table with a UUID primary key and approximately 1000-byte records
2. WHEN inserting data THEN the system SHALL use bulk insertions of 100 records per batch
3. WHEN the benchmark completes THEN the system SHALL output the total time from insertion start to completion

### Requirement 2

**User Story:** As a performance engineer, I want to pre-generate UUID keys before insertion, so that key generation doesn't become a bottleneck during the benchmark.

#### Acceptance Criteria

1. WHEN the program initializes THEN the system SHALL pre-generate all required UUID keys before starting insertions
2. WHEN generating UUIDs THEN the system SHALL support both UUID v4 and UUID v7 formats
3. WHEN inserting records THEN the system SHALL use the pre-generated UUIDs as primary keys

### Requirement 3

**User Story:** As a benchmark operator, I want configurable options for data volume and UUID version, so that I can test different scenarios and UUID performance characteristics.

#### Acceptance Criteria

1. WHEN running the program THEN the system SHALL accept a command-line option to specify the total number of records to insert
2. WHEN running the program THEN the system SHALL accept a command-line option to choose between UUID v4 and UUID v7
3. WHEN invalid options are provided THEN the system SHALL display usage information and exit gracefully

### Requirement 4

**User Story:** As a performance analyst, I want accurate timing measurements of the insertion process, so that I can analyze database performance metrics.

#### Acceptance Criteria

1. WHEN starting insertions THEN the system SHALL record the start timestamp
2. WHEN all insertions complete THEN the system SHALL record the end timestamp and calculate the duration
3. WHEN the benchmark finishes THEN the system SHALL output the total insertion time in a readable format
4. WHEN timing measurements are taken THEN the system SHALL exclude UUID pre-generation time from the insertion benchmark

### Requirement 5

**User Story:** As a database tester, I want the program to handle database connections and errors gracefully, so that benchmark results are reliable and the program doesn't crash unexpectedly.

#### Acceptance Criteria

1. WHEN connecting to PostgreSQL THEN the system SHALL handle connection failures with appropriate error messages
2. WHEN performing insertions THEN the system SHALL handle database errors and report them clearly
3. WHEN database operations fail THEN the system SHALL clean up resources and exit gracefully
4. WHEN the program completes THEN the system SHALL properly close database connections
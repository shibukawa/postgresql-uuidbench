package main

import (
	"regexp"
	"strings"
	"testing"

	"github.com/google/uuid"
)

// TestGenerateUUIDv4 tests UUID v4 generation for format correctness
func TestGenerateUUIDv4(t *testing.T) {
	tests := []struct {
		name string
	}{
		{"Generate single UUID v4"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := generateUUIDv4()

			// Test that result is not empty
			if result == "" {
				t.Error("generateUUIDv4() returned empty string")
			}

			// Test UUID format (8-4-4-4-12 hexadecimal digits)
			uuidRegex := regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`)
			if !uuidRegex.MatchString(result) {
				t.Errorf("generateUUIDv4() = %v, does not match UUID v4 format", result)
			}

			// Test that it can be parsed as valid UUID
			parsedUUID, err := uuid.Parse(result)
			if err != nil {
				t.Errorf("generateUUIDv4() = %v, cannot be parsed as UUID: %v", result, err)
			}

			// Test that it's actually version 4
			if parsedUUID.Version() != 4 {
				t.Errorf("generateUUIDv4() = %v, expected version 4, got version %d", result, parsedUUID.Version())
			}
		})
	}
}

// TestGenerateUUIDv7 tests UUID v7 generation for format correctness
func TestGenerateUUIDv7(t *testing.T) {
	tests := []struct {
		name    string
		wantErr bool
	}{
		{"Generate single UUID v7", false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result, err := generateUUIDv7()

			if (err != nil) != tt.wantErr {
				t.Errorf("generateUUIDv7() error = %v, wantErr %v", err, tt.wantErr)
				return
			}

			if !tt.wantErr {
				// Test that result is not empty
				if result == "" {
					t.Error("generateUUIDv7() returned empty string")
				}

				// Test UUID format (8-4-4-4-12 hexadecimal digits)
				uuidRegex := regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-7[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`)
				if !uuidRegex.MatchString(result) {
					t.Errorf("generateUUIDv7() = %v, does not match UUID v7 format", result)
				}

				// Test that it can be parsed as valid UUID
				parsedUUID, err := uuid.Parse(result)
				if err != nil {
					t.Errorf("generateUUIDv7() = %v, cannot be parsed as UUID: %v", result, err)
				}

				// Test that it's actually version 7
				if parsedUUID.Version() != 7 {
					t.Errorf("generateUUIDv7() = %v, expected version 7, got version %d", result, parsedUUID.Version())
				}
			}
		})
	}
}

// TestGenerateUUIDs tests batch UUID generation with various input combinations
func TestGenerateUUIDs(t *testing.T) {
	tests := []struct {
		name    string
		count   int
		version string
		wantErr bool
	}{
		{"Generate 5 UUID v4", 5, "v4", false},
		{"Generate 10 UUID v7", 10, "v7", false},
		{"Generate 1 UUID v4", 1, "v4", false},
		{"Generate 1 UUID v7", 1, "v7", false},
		{"PostgreSQL v4pg - empty result", 5, "v4pg", false},
		{"PostgreSQL v7pg - empty result", 10, "v7pg", false},
		{"Invalid count - zero", 0, "v4", true},
		{"Invalid count - negative", -1, "v4", true},
		{"Invalid version - empty", 5, "", true},
		{"Invalid version - v5", 5, "v5", true},
		{"Invalid version - invalid", 5, "invalid", true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result, err := generateUUIDs(tt.count, tt.version)

			if (err != nil) != tt.wantErr {
				t.Errorf("generateUUIDs() error = %v, wantErr %v", err, tt.wantErr)
				return
			}

			if !tt.wantErr {
				// For PostgreSQL generation, expect empty slice
				if tt.version == "v4pg" || tt.version == "v7pg" {
					if len(result) != 0 {
						t.Errorf("generateUUIDs() for PostgreSQL generation returned %d UUIDs, expected 0", len(result))
					}
					return
				}

				// Test correct count for pre-generated UUIDs
				if len(result) != tt.count {
					t.Errorf("generateUUIDs() returned %d UUIDs, expected %d", len(result), tt.count)
				}

				// Test all UUIDs are valid and correct version
				for i, uuidStr := range result {
					if uuidStr == "" {
						t.Errorf("generateUUIDs() UUID at index %d is empty", i)
						continue
					}

					parsedUUID, err := uuid.Parse(uuidStr)
					if err != nil {
						t.Errorf("generateUUIDs() UUID at index %d (%s) is invalid: %v", i, uuidStr, err)
						continue
					}

					expectedVersion := 4
					if tt.version == "v7" {
						expectedVersion = 7
					}

					if int(parsedUUID.Version()) != expectedVersion {
						t.Errorf("generateUUIDs() UUID at index %d has version %d, expected %d",
							i, parsedUUID.Version(), expectedVersion)
					}
				}

				// Test uniqueness (no duplicates)
				seen := make(map[string]bool)
				for i, uuidStr := range result {
					if seen[uuidStr] {
						t.Errorf("generateUUIDs() found duplicate UUID at index %d: %s", i, uuidStr)
					}
					seen[uuidStr] = true
				}
			}
		})
	}
}

// TestValidateDatabaseURL tests database URL validation with various input combinations
func TestValidateDatabaseURL(t *testing.T) {
	tests := []struct {
		name        string
		databaseURL string
		wantErr     bool
	}{
		{"Valid postgres URL", "postgres://user:pass@localhost:5432/testdb", false},
		{"Valid postgresql URL", "postgresql://user:pass@localhost:5432/testdb", false},
		{"Valid URL with port", "postgres://user:pass@localhost:5432/testdb", false},
		{"Valid URL without port", "postgres://user:pass@localhost/testdb", false},
		{"Empty URL", "", true},
		{"Missing scheme", "user:pass@localhost/testdb", true},
		{"Invalid scheme", "mysql://user:pass@localhost/testdb", true},
		{"Missing host", "postgres://user:pass@/testdb", true},
		{"Missing database name", "postgres://user:pass@localhost:5432/", true},
		{"Missing database name - no path", "postgres://user:pass@localhost:5432", true},
		{"Invalid URL format", "not-a-url", true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := validateDatabaseURL(tt.databaseURL)
			if (err != nil) != tt.wantErr {
				t.Errorf("validateDatabaseURL() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}

// TestValidateRecordCount tests record count validation with various input combinations
func TestValidateRecordCount(t *testing.T) {
	tests := []struct {
		name    string
		records int
		wantErr bool
	}{
		{"Valid small count", 1, false},
		{"Valid medium count", 1000, false},
		{"Valid large count", 1000000, false},
		{"Valid max count", 100000000, false},
		{"Invalid zero count", 0, true},
		{"Invalid negative count", -1, true},
		{"Invalid negative large count", -1000, true},
		{"Invalid too large count", 100000001, true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := validateRecordCount(tt.records)
			if (err != nil) != tt.wantErr {
				t.Errorf("validateRecordCount() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}

// TestValidateUUIDVersion tests UUID version validation with various input combinations
func TestValidateUUIDVersion(t *testing.T) {
	tests := []struct {
		name    string
		version string
		wantErr bool
	}{
		{"Valid v4", "v4", false},
		{"Valid v7", "v7", false},
		{"Valid v4pg", "v4pg", false},
		{"Valid v7pg", "v7pg", false},
		{"Valid V4 uppercase", "V4", false},
		{"Valid V7 uppercase", "V7", false},
		{"Valid V4PG uppercase", "V4PG", false},
		{"Valid V7PG uppercase", "V7PG", false},
		{"Valid v4 with spaces", " v4 ", false},
		{"Valid v7 with spaces", " v7 ", false},
		{"Valid v4pg with spaces", " v4pg ", false},
		{"Valid v7pg with spaces", " v7pg ", false},
		{"Empty version", "", true},
		{"Invalid v1", "v1", true},
		{"Invalid v5", "v5", true},
		{"Invalid version", "invalid", true},
		{"Invalid number", "4", true},
		{"Invalid format", "version4", true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := validateUUIDVersion(tt.version)
			if (err != nil) != tt.wantErr {
				t.Errorf("validateUUIDVersion() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}

// TestValidateRecordSize tests record size validation with various input combinations
func TestValidateRecordSize(t *testing.T) {
	tests := []struct {
		name    string
		size    int
		wantErr bool
	}{
		{"Valid minimum size", 1, false},
		{"Valid small size", 100, false},
		{"Valid default size", 1000, false},
		{"Valid large size", 100000, false},
		{"Valid maximum size", 1000000, false},
		{"Invalid zero size", 0, true},
		{"Invalid negative size", -1, true},
		{"Invalid negative large size", -1000, true},
		{"Invalid too large size", 1000001, true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := validateRecordSize(tt.size)
			if (err != nil) != tt.wantErr {
				t.Errorf("validateRecordSize() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}

// TestGenerateRandomData tests random data generation function
func TestGenerateRandomData(t *testing.T) {
	tests := []struct {
		name    string
		size    int
		wantErr bool
	}{
		{"Generate 1 byte", 1, false},
		{"Generate 100 bytes", 100, false},
		{"Generate 1000 bytes", 1000, false},
		{"Generate 10000 bytes", 10000, false},
		{"Invalid zero size", 0, true},
		{"Invalid negative size", -1, true},
		{"Invalid too large size", 10000001, true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result, err := generateRandomData(tt.size)

			if (err != nil) != tt.wantErr {
				t.Errorf("generateRandomData() error = %v, wantErr %v", err, tt.wantErr)
				return
			}

			if !tt.wantErr {
				// Test correct size
				if len(result) != tt.size {
					t.Errorf("generateRandomData() returned %d bytes, expected %d", len(result), tt.size)
				}

				// Test that result contains only valid characters
				validChars := "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789 "
				for i, char := range result {
					if !strings.ContainsRune(validChars, char) {
						t.Errorf("generateRandomData() contains invalid character at position %d: %c", i, char)
						break
					}
				}

				// Test that result is not empty for positive sizes
				if tt.size > 0 && result == "" {
					t.Error("generateRandomData() returned empty string for positive size")
				}
			}
		})
	}
}

// TestCreateRecords tests record creation with pre-generated UUIDs and random data
func TestCreateRecords(t *testing.T) {
	// Helper function to generate test UUIDs
	generateTestUUIDs := func(count int) []string {
		uuids := make([]string, count)
		for i := range count {
			uuids[i] = generateUUIDv4()
		}
		return uuids
	}

	tests := []struct {
		name       string
		uuids      []string
		recordSize int
		wantErr    bool
	}{
		{"Create 1 record", generateTestUUIDs(1), 100, false},
		{"Create 5 records", generateTestUUIDs(5), 1000, false},
		{"Create 10 records", generateTestUUIDs(10), 500, false},
		{"Empty UUIDs slice - PostgreSQL generation", []string{}, 100, false},
		{"Invalid record size - zero", generateTestUUIDs(1), 0, true},
		{"Invalid record size - negative", generateTestUUIDs(1), -1, true},
		{"UUIDs with empty string", []string{"valid-uuid", ""}, 100, true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result, err := createRecords(tt.uuids, tt.recordSize)

			if (err != nil) != tt.wantErr {
				t.Errorf("createRecords() error = %v, wantErr %v", err, tt.wantErr)
				return
			}

			if !tt.wantErr {
				// For PostgreSQL generation (empty UUIDs), expect empty records
				if len(tt.uuids) == 0 {
					if len(result) != 0 {
						t.Errorf("createRecords() for PostgreSQL generation returned %d records, expected 0", len(result))
					}
					return
				}

				// Test correct count for pre-generated UUIDs
				if len(result) != len(tt.uuids) {
					t.Errorf("createRecords() returned %d records, expected %d", len(result), len(tt.uuids))
				}

				// Test each record
				for i, record := range result {
					// Test UUID matches
					if record.ID != tt.uuids[i] {
						t.Errorf("createRecords() record %d has ID %s, expected %s", i, record.ID, tt.uuids[i])
					}

					// Test data is empty (since we insert NULL)
					if record.Data != "" {
						t.Errorf("createRecords() record %d has non-empty data %q, expected empty string", i, record.Data)
					}
				}
			}
		})
	}
}

// TestCreateRecordsWithInvalidUUIDs tests createRecords with various invalid UUID scenarios
func TestCreateRecordsWithInvalidUUIDs(t *testing.T) {
	tests := []struct {
		name       string
		uuids      []string
		recordSize int
		wantErr    bool
	}{
		{"Valid UUIDs", []string{generateUUIDv4(), generateUUIDv4()}, 100, false},
		// Note: createRecords doesn't validate UUID format, only checks for empty strings
		{"Invalid UUID format - allowed", []string{"not-a-uuid"}, 100, false},
		{"Mixed valid and invalid - allowed", []string{generateUUIDv4(), "invalid-uuid"}, 100, false},
		{"Empty UUID in middle", []string{generateUUIDv4(), "", generateUUIDv4()}, 100, true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result, err := createRecords(tt.uuids, tt.recordSize)

			if (err != nil) != tt.wantErr {
				t.Errorf("createRecords() error = %v, wantErr %v", err, tt.wantErr)
				return
			}

			if !tt.wantErr {
				// Verify that records were created with the provided UUIDs (even if invalid format)
				if len(result) != len(tt.uuids) {
					t.Errorf("createRecords() returned %d records, expected %d", len(result), len(tt.uuids))
				}

				for i, record := range result {
					if record.ID != tt.uuids[i] {
						t.Errorf("createRecords() record %d has ID %s, expected %s", i, record.ID, tt.uuids[i])
					}
				}
			}
		})
	}
}

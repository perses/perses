// Copyright The Perses Authors
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
// http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package databasesql

import (
	"errors"
	"fmt"
	"testing"

	"github.com/go-sql-driver/mysql"
	"github.com/jackc/pgx/v5/pgconn"
	databaseModel "github.com/perses/perses/internal/api/database/model"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Test #13 — the replica-race fix. A losing INSERT race is rejected by the
// primary key as a driver-level duplicate-key error. Create must translate it
// into a *bare* *databaseModel.Error{Code: ErrorCodeConflict} (never wrapped),
// because IsKeyConflict/IsKeyNotFound use a direct err.(*Error) type assertion
// that a wrapped error would silently defeat — turning a safe
// get→ownership→update handoff into an unhandled failure.
func TestIsDuplicateKeyError(t *testing.T) {
	testSuite := []struct {
		title    string
		err      error
		expected bool
	}{
		{
			title:    "mysql duplicate entry (1062)",
			err:      &mysql.MySQLError{Number: 1062, Message: "Duplicate entry"},
			expected: true,
		},
		{
			title:    "mysql duplicate entry wrapped",
			err:      fmt.Errorf("insert failed: %w", &mysql.MySQLError{Number: 1062}),
			expected: true,
		},
		{
			title:    "mysql other error (e.g. 1045 access denied)",
			err:      &mysql.MySQLError{Number: 1045},
			expected: false,
		},
		{
			title:    "postgres unique_violation (23505)",
			err:      &pgconn.PgError{Code: "23505", Message: "duplicate key value violates unique constraint"},
			expected: true,
		},
		{
			title:    "postgres unique_violation wrapped",
			err:      fmt.Errorf("insert failed: %w", &pgconn.PgError{Code: "23505"}),
			expected: true,
		},
		{
			title:    "postgres other error (e.g. 23503 foreign_key_violation)",
			err:      &pgconn.PgError{Code: "23503"},
			expected: false,
		},
		{
			title:    "unrelated error",
			err:      errors.New("connection refused"),
			expected: false,
		},
		{
			title:    "nil error",
			err:      nil,
			expected: false,
		},
	}
	for _, test := range testSuite {
		t.Run(test.title, func(t *testing.T) {
			assert.Equal(t, test.expected, isDuplicateKeyError(test.err))
		})
	}
}

// The error Create returns on a lost race must be a bare *databaseModel.Error
// with ErrorCodeConflict, recognized by IsKeyConflict's direct type assertion.
// translateCreateError is exactly the code path Create takes on an INSERT
// failure, so this test bites if someone wraps the conflict (e.g. with
// fmt.Errorf("...%w", err)): IsKeyConflict would then return false and break the
// discovery conflict→update path.
func TestTranslateCreateError(t *testing.T) {
	// A driver duplicate-key error becomes a bare conflict *Error.
	dupErr := translateCreateError(&mysql.MySQLError{Number: 1062}, "my-datasource")
	require.True(t, databaseModel.IsKeyConflict(dupErr), "duplicate-key INSERT must yield a conflict recognized by IsKeyConflict")
	assert.False(t, databaseModel.IsKeyNotFound(dupErr))
	var conflict *databaseModel.Error
	require.ErrorAs(t, dupErr, &conflict)
	assert.Equal(t, "my-datasource", conflict.Key)
	assert.Equal(t, databaseModel.ErrorCodeConflict, conflict.Code)
	// It must be the bare value, not a wrapper around it: a type assertion
	// (what IsKeyConflict does) must succeed directly.
	_, isBare := dupErr.(*databaseModel.Error)
	assert.True(t, isBare, "the conflict error must be a bare *databaseModel.Error, never wrapped")

	// A non-duplicate error is passed through unchanged.
	other := errors.New("connection refused")
	assert.Same(t, other, translateCreateError(other, "my-datasource"))

	// A Postgres unique_violation is translated too.
	pgErr := translateCreateError(&pgconn.PgError{Code: "23505"}, "my-datasource")
	assert.True(t, databaseModel.IsKeyConflict(pgErr))
}

// Documents why translateCreateError returns the bare error: a wrapped variant
// is NOT recognized by the direct type assertion IsKeyConflict relies on.
func TestWrappedConflictIsNotRecognized(t *testing.T) {
	conflictErr := &databaseModel.Error{Key: "my-datasource", Code: databaseModel.ErrorCodeConflict}
	assert.True(t, databaseModel.IsKeyConflict(conflictErr))
	wrapped := fmt.Errorf("globaldatasource create: %w", conflictErr)
	assert.False(t, databaseModel.IsKeyConflict(wrapped), "wrapped *Error{409} is NOT recognized by the direct type assertion")
}

// TestJSONExtractPath pins the MySQL JSON expression used by the conditional
// delete (DeleteIfJSONFieldEquals). The live DELETE cannot be exercised without
// a MySQL server, so this guards the one piece of dialect-specific SQL: the
// predicate must read the dotted document path as an unquoted scalar so it can
// be compared to the plain RFC3339 string the globaldatasource DAO binds.
func TestJSONExtractPath(t *testing.T) {
	assert.Equal(t,
		"JSON_UNQUOTE(JSON_EXTRACT(doc, '$.source.discovery.last_seen'))",
		jsonExtractPath("source.discovery.last_seen"),
	)
}

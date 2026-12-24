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

package sqlproxy

import (
	"testing"

	datasourceSQL "github.com/perses/spec/go/datasource/proxy/sql"
	"github.com/stretchr/testify/assert"
)

var allDrivers = []datasourceSQL.Driver{datasourceSQL.DriverPostgreSQL, datasourceSQL.DriverMySQL, datasourceSQL.DriverMariaDB}

func TestSanitizeAndValidateQuery(t *testing.T) {
	tests := []struct {
		name          string
		query         string
		expectedValid bool
		expectClean   bool // whether we should check that cleanQuery is not empty
	}{
		// Valid read-only queries
		{
			name:          "simple SELECT",
			query:         "SELECT * FROM users",
			expectedValid: true,
			expectClean:   true,
		},
		{
			name:          "SELECT with WHERE",
			query:         "SELECT id, name FROM users WHERE id = 1",
			expectedValid: true,
			expectClean:   true,
		},
		{
			name:          "SELECT with JOIN",
			query:         "SELECT u.id, o.order_id FROM users u JOIN orders o ON u.id = o.user_id",
			expectedValid: true,
			expectClean:   true,
		},
		{
			name:          "SELECT with GROUP BY",
			query:         "SELECT department, COUNT(*) FROM employees GROUP BY department",
			expectedValid: true,
			expectClean:   true,
		},
		{
			name:          "SELECT with ORDER BY",
			query:         "SELECT * FROM products ORDER BY price DESC",
			expectedValid: true,
			expectClean:   true,
		},
		{
			name:          "SELECT with LIMIT",
			query:         "SELECT * FROM logs LIMIT 100 OFFSET 10",
			expectedValid: true,
			expectClean:   true,
		},
		{
			name:          "SELECT with single-line comment - comment is removed",
			query:         "-- get all users\nSELECT * FROM users",
			expectedValid: true,
			expectClean:   true,
		},
		{
			name:          "SELECT with multi-line comment - comment is removed",
			query:         "/* get all users */ SELECT * FROM users",
			expectedValid: true,
			expectClean:   true,
		},
		{
			name:          "SELECT with leading whitespace",
			query:         "   \n   SELECT * FROM users",
			expectedValid: true,
			expectClean:   true,
		},
		{
			name:          "lowercase select",
			query:         "select * from users",
			expectedValid: true,
			expectClean:   true,
		},
		{
			name:          "mixed case select",
			query:         "SeLeCt * FrOm users",
			expectedValid: true,
			expectClean:   true,
		},
		// Invalid queries with write operations
		{
			name:          "INSERT query",
			query:         "INSERT INTO users (name) VALUES ('John')",
			expectedValid: false,
			expectClean:   false,
		},
		{
			name:          "UPDATE query",
			query:         "UPDATE users SET name = 'Jane' WHERE id = 1",
			expectedValid: false,
			expectClean:   false,
		},
		{
			name:          "DELETE query",
			query:         "DELETE FROM users WHERE id = 1",
			expectedValid: false,
			expectClean:   false,
		},
		{
			name:          "DROP TABLE query",
			query:         "DROP TABLE users",
			expectedValid: false,
			expectClean:   false,
		},
		{
			name:          "ALTER TABLE query",
			query:         "ALTER TABLE users ADD COLUMN email VARCHAR(255)",
			expectedValid: false,
			expectClean:   false,
		},
		{
			name:          "CREATE TABLE query",
			query:         "CREATE TABLE users (id INT PRIMARY KEY)",
			expectedValid: false,
			expectClean:   false,
		},
		{
			name:          "TRUNCATE query",
			query:         "TRUNCATE TABLE users",
			expectedValid: false,
			expectClean:   false,
		},
		{
			name:          "REPLACE query",
			query:         "REPLACE INTO users VALUES (1, 'John')",
			expectedValid: false,
			expectClean:   false,
		},
		{
			name:          "GRANT query",
			query:         "GRANT SELECT ON users TO role_name",
			expectedValid: false,
			expectClean:   false,
		},
		{
			name:          "REVOKE query",
			query:         "REVOKE SELECT ON users FROM role_name",
			expectedValid: false,
			expectClean:   false,
		},
		// Dangerous queries hidden in comments - comments are removed so the query is safe
		{
			name:          "DELETE in single-line comment with SELECT (now safe after comment removal)",
			query:         "-- DELETE FROM users\nSELECT * FROM users",
			expectedValid: true, // After removing comment, only SELECT remains
			expectClean:   true,
		},
		{
			name:          "INSERT after multi-line comment prefix",
			query:         "/* comment */ INSERT INTO users VALUES (1)",
			expectedValid: false, // After removing comment, INSERT remains
			expectClean:   false,
		},
		{
			name:          "UPDATE after multi-line comment",
			query:         "/* multi\nline\ncomment */ UPDATE users SET name = 'John'",
			expectedValid: false, // After removing comment, UPDATE remains
			expectClean:   false,
		},
		// Edge cases
		{
			name:          "empty query",
			query:         "",
			expectedValid: false,
			expectClean:   false,
		},
		{
			name:          "whitespace only should be rejected",
			query:         "   \n  \t  ",
			expectedValid: false,
			expectClean:   false,
		},
		{
			name:          "comment with no actual query should be rejected",
			query:         "-- just a comment",
			expectedValid: false,
			expectClean:   false,
		},
		{
			name:          "multi-line comment with no actual query should be rejected",
			query:         "/* just a comment */",
			expectedValid: false,
			expectClean:   false,
		},
		// Query strings with writing keywords not at the start
		{
			name:          "SELECT with DELETE in string literal",
			query:         "SELECT name FROM users WHERE description LIKE '%DELETE%'",
			expectedValid: true,
			expectClean:   true,
		},
		{
			name:          "SELECT with INSERT in column name reference",
			query:         "SELECT user_insert_date FROM users",
			expectedValid: true,
			expectClean:   true,
		},
		// Other read statements
		{
			name:          "WITH",
			query:         "WITH recent AS (SELECT * FROM logs WHERE ts > now() - interval '1 hour') SELECT count(*) FROM recent",
			expectedValid: true,
			expectClean:   true,
		},
		{
			name:          "SHOW",
			query:         "SHOW TABLES",
			expectedValid: true,
			expectClean:   true,
		},
		{
			name:          "DESCRIBE",
			query:         "DESCRIBE users",
			expectedValid: true,
			expectClean:   true,
		},
		{
			name:          "EXPLAIN",
			query:         "EXPLAIN SELECT * FROM users",
			expectedValid: true,
			expectClean:   true,
		},
		{
			name:          "VALUES",
			query:         "VALUES (1, 'a'), (2, 'b')",
			expectedValid: true,
			expectClean:   true,
		},
		{
			name:          "TABLE",
			query:         "TABLE users",
			expectedValid: true,
			expectClean:   true,
		},
		{
			name:          "parenthesized SELECT",
			query:         "(SELECT 1) UNION (SELECT 2)",
			expectedValid: true,
			expectClean:   true,
		},
		{
			name:          "SELECT without space before the columns",
			query:         "SELECT*FROM users",
			expectedValid: true,
			expectClean:   true,
		},
		// Statements modifying data or the schema that are not in the list of the most common write statements
		{
			name:          "CALL of a stored procedure",
			query:         "CALL wipe()",
			expectedValid: false,
			expectClean:   false,
		},
		{
			name:          "PostgreSQL anonymous code block",
			query:         "DO $$BEGIN DELETE FROM users; END$$",
			expectedValid: false,
			expectClean:   false,
		},
		{
			name:          "MySQL RENAME TABLE",
			query:         "RENAME TABLE users TO old_users",
			expectedValid: false,
			expectClean:   false,
		},
		{
			name:          "MERGE",
			query:         "MERGE INTO users USING new_users ON users.id = new_users.id WHEN MATCHED THEN DELETE",
			expectedValid: false,
			expectClean:   false,
		},
		{
			name:          "PostgreSQL COPY",
			query:         "COPY users FROM PROGRAM 'id'",
			expectedValid: false,
			expectClean:   false,
		},
		{
			name:          "SET",
			query:         "SET search_path TO attacker",
			expectedValid: false,
			expectClean:   false,
		},
		{
			name:          "COMMIT",
			query:         "COMMIT",
			expectedValid: false,
			expectClean:   false,
		},
		{
			name:          "keyword only starting with SELECT",
			query:         "SELECTED * FROM users",
			expectedValid: false,
			expectClean:   false,
		},
		// File-writing forms rejected even though they start with SELECT
		{
			name:          "SELECT INTO OUTFILE",
			query:         "SELECT @@version INTO OUTFILE '/var/lib/mysql/pwned.txt'",
			expectedValid: false,
			expectClean:   false,
		},
		{
			name:          "SELECT INTO DUMPFILE",
			query:         "SELECT 'a' INTO DUMPFILE '/tmp/pwned'",
			expectedValid: false,
			expectClean:   false,
		},
		{
			name:          "INTO OUTFILE after a CTE",
			query:         "WITH cte AS (SELECT 1) SELECT * FROM cte INTO OUTFILE '/tmp/pwned'",
			expectedValid: false,
			expectClean:   false,
		},
		{
			name:          "INTO OUTFILE with a newline between keywords",
			query:         "SELECT 1 INTO\nOUTFILE '/tmp/pwned'",
			expectedValid: false,
			expectClean:   false,
		},
		{
			name:          "INTO OUTFILE in a string literal is rejected too (accepted trade-off)",
			query:         "SELECT 'INTO OUTFILE'",
			expectedValid: false,
			expectClean:   false,
		},
		// MySQL and MariaDB accept separators between INTO and OUTFILE / DUMPFILE other than whitespace.
		{
			name:          "INTO OUTFILE with a # comment between keywords",
			query:         "SELECT 1 INTO#x\nOUTFILE '/tmp/pwned'",
			expectedValid: false,
			expectClean:   false,
		},
		{
			name:          "INTO DUMPFILE with a # comment between keywords",
			query:         "SELECT 'a' INTO#x\nDUMPFILE '/tmp/pwned'",
			expectedValid: false,
			expectClean:   false,
		},
		{
			name:          "lowercase into outfile with a # comment between keywords",
			query:         "select 1 into#x\noutfile '/tmp/pwned'",
			expectedValid: false,
			expectClean:   false,
		},
		{
			name:          "INTO OUTFILE with a vertical tab between keywords",
			query:         "SELECT 1 INTO\vOUTFILE '/tmp/pwned'",
			expectedValid: false,
			expectClean:   false,
		},
		// Removing the empty comment rebuilds an executable comment: the database reads "/*!50000OUTFILE*/" as OUTFILE,
		// although a digit precedes it.
		{
			name:          "INTO OUTFILE in an executable comment rebuilt by the comment removal",
			query:         "SELECT 1 INTO //**/*!50000OUTFILE*/ '/tmp/pwned'",
			expectedValid: false,
			expectClean:   false,
		},
		{
			name:          "INTO DUMPFILE in an executable comment rebuilt by the comment removal",
			query:         "SELECT 'a' INTO //**/*!50000DUMPFILE*/ '/tmp/pwned'",
			expectedValid: false,
			expectClean:   false,
		},
		{
			name:          "INTO OUTFILE in a MariaDB executable comment rebuilt by the comment removal",
			query:         "SELECT 1 INTO //**/*M!100000OUTFILE*/ '/tmp/pwned'",
			expectedValid: false,
			expectClean:   false,
		},
		{
			// With sql_mode=NO_BACKSLASH_ESCAPES, the string ends after the backslash and the clause is executed.
			// The check must therefore not skip what looks like a string.
			name:          "INTO OUTFILE after a string ending with a backslash",
			query:         `SELECT 'a\' INTO OUTFILE '/tmp/pwned' -- '`,
			expectedValid: false,
			expectClean:   false,
		},
		{
			name:          "identifier containing outfile is rejected too (accepted trade-off)",
			query:         "SELECT outfile_path FROM exports",
			expectedValid: false,
			expectClean:   false,
		},
		{
			name:          "SELECT INTO a user variable remains allowed",
			query:         "SELECT 1 INTO @x",
			expectedValid: true,
			expectClean:   true,
		},
		{
			name:          "form feed before SELECT is trimmed",
			query:         "\fSELECT 1",
			expectedValid: true,
			expectClean:   true,
		},
	}

	for _, tt := range tests {
		for _, driver := range allDrivers {
			t.Run(tt.name+" "+string(driver), func(t *testing.T) {
				cleanQuery, isValid := sanitizeAndValidateQuery(tt.query, driver)
				assert.Equal(t, tt.expectedValid, isValid, "query: %q", tt.query)
				if tt.expectClean {
					assert.NotEmpty(t, cleanQuery, "expected non-empty clean query for: %q", tt.query)
				} else {
					assert.Empty(t, cleanQuery, "expected empty clean query for: %q", tt.query)
				}
			})
		}
	}
}

func TestSanitizeAndValidateQuery_CleanQueryOutput(t *testing.T) {
	// Test that the cleaned query has comments removed
	tests := []struct {
		name               string
		query              string
		expectedCleanQuery string
		expectedValid      bool
	}{
		{
			name:               "single-line comment removed",
			query:              "-- comment\nSELECT * FROM users",
			expectedCleanQuery: "SELECT * FROM users",
			expectedValid:      true,
		},
		{
			name:               "multi-line comment removed",
			query:              "/* comment */ SELECT * FROM users",
			expectedCleanQuery: "SELECT * FROM users",
			expectedValid:      true,
		},
		{
			name:               "inline comment removed",
			query:              "SELECT * FROM users /* where id = 1 */",
			expectedCleanQuery: "SELECT * FROM users",
			expectedValid:      true,
		},
		{
			name:               "multiple comments removed",
			query:              "-- first\n/* second */ SELECT * FROM users -- third",
			expectedCleanQuery: "SELECT * FROM users",
			expectedValid:      true,
		},
		{
			// # starts a comment in MySQL, but it is an operator in PostgreSQL: it must not be removed.
			name:               "PostgreSQL # operators are kept",
			query:              "SELECT data #>> '{a,b}', data #- '{c}', 5 # 3 FROM t",
			expectedCleanQuery: "SELECT data #>> '{a,b}', data #- '{c}', 5 # 3 FROM t",
			expectedValid:      true,
		},
	}

	for _, tt := range tests {
		for _, driver := range allDrivers {
			t.Run(tt.name+" "+string(driver), func(t *testing.T) {
				cleanQuery, isValid := sanitizeAndValidateQuery(tt.query, driver)
				assert.Equal(t, tt.expectedValid, isValid)
				// The clean query should be trimmed and have comments removed
				assert.Equal(t, tt.expectedCleanQuery, cleanQuery)
			})
		}
	}
}

func TestRemoveSQLComments(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		expected string
	}{
		{
			name:     "no comments",
			input:    "SELECT * FROM users",
			expected: "SELECT * FROM users",
		},
		{
			name:     "single-line comment at start",
			input:    "-- comment\nSELECT * FROM users",
			expected: "\nSELECT * FROM users",
		},
		{
			name:     "multi-line comment",
			input:    "/* comment */ SELECT * FROM users",
			expected: " SELECT * FROM users",
		},
		{
			name:     "nested-looking comments",
			input:    "SELECT /* inner */ * FROM users",
			expected: "SELECT  * FROM users",
		},
		{
			name:     "multiple comments",
			input:    "-- first\n/* second */ SELECT * -- third",
			expected: "\n SELECT * ",
		},
		{
			name:     "comment at end",
			input:    "SELECT * FROM users -- this is the end",
			expected: "SELECT * FROM users ",
		},
		{
			name:     "unclosed multi-line comment (rest is treated as comment)",
			input:    "SELECT * FROM /* comment",
			expected: "SELECT * FROM t", // Only the 't' from 'comment' is left
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := removeSQLComments(tt.input, datasourceSQL.DriverPostgreSQL)
			assert.Equal(t, tt.expected, result, "input: %q", tt.input)
		})
	}
}

// What looks like a comment inside quotes is a part of the string or of the identifier.
func TestSanitizeAndValidateQuery_Quotes(t *testing.T) {
	postgres := []datasourceSQL.Driver{datasourceSQL.DriverPostgreSQL}
	mysql := []datasourceSQL.Driver{datasourceSQL.DriverMySQL, datasourceSQL.DriverMariaDB}
	tests := []struct {
		name    string
		drivers []datasourceSQL.Driver
		query   string
		// The query expected to be executed. Empty when it is the query itself.
		expected string
	}{
		{name: "string containing --", drivers: allDrivers, query: "SELECT * FROM t WHERE host = 'web--1'"},
		{name: "string containing /*", drivers: allDrivers, query: "SELECT * FROM t WHERE path = '/api/*' AND a = 1"},
		{name: "string with a doubled quote", drivers: allDrivers, query: "SELECT 'it''s -- here', 2"},
		{name: "double-quoted text", drivers: allDrivers, query: `SELECT "a--b", "c/*d" FROM t`},
		{name: "comment after a string", drivers: allDrivers, query: "SELECT '--' -- it's a comment", expected: "SELECT '--'"},
		{name: "backslash escaped quote", drivers: mysql, query: `SELECT 'it\'s -- here', 2`},
		{name: "string ending with a backslash", drivers: postgres, query: `SELECT 'C:\' -- dir`, expected: `SELECT 'C:\'`},
		{name: "escape string", drivers: postgres, query: `SELECT E'it\'s -- here', 2`},
		{name: "escape string with a doubled quote", drivers: postgres, query: `SELECT E'a''\' -- b', 2`},
		{name: "identifier ending with e", drivers: postgres, query: `SELECT type'C:\' -- dir`, expected: `SELECT type'C:\'`},
		{name: "backtick identifier", drivers: mysql, query: "SELECT `a--b` FROM t"},
		{name: "dollar-quoted string", drivers: postgres, query: "SELECT $$a -- b /* c$$, 2"},
		{name: "tagged dollar-quoted string", drivers: postgres, query: "SELECT $x$a $$ -- b$x$, 2"},
		{name: "parameters are not dollar quotes", drivers: postgres, query: "SELECT $1, $2 -- c", expected: "SELECT $1, $2"},
		{name: "# is an operator before a string over two lines", drivers: postgres, query: "SELECT data #>> '{a}', 'x\n--y' AS s FROM t"},
		{name: "backslash escaped double quote", drivers: mysql, query: `SELECT "it\"s -- here", 2`},
		{name: "unclosed string", drivers: allDrivers, query: "SELECT 'a -- b"},
		{name: "unclosed backtick identifier", drivers: mysql, query: "SELECT `a -- b"},
		{name: "unclosed dollar-quoted string", drivers: postgres, query: "SELECT $x$a -- b"},
		{name: "backslash at the end", drivers: allDrivers, query: `SELECT 'a -- b\`},
		{name: "dollar quote with a non-ASCII tag", drivers: postgres, query: "SELECT $é1$a -- b$é1$, 2"},
		{name: "$$ within an identifier starts no string", drivers: postgres, query: "SELECT 1 AS a$$b, '$$ -- x' AS v"},
		{name: "dollar quote with an emoji as tag", drivers: postgres, query: "SELECT $😀$a -- b$😀$, 2"},
		{name: "quote in a # comment", drivers: mysql, query: "SELECT 1 # it's\n-- c\nFROM t", expected: "SELECT 1 # it's\n\nFROM t"},
	}

	for _, tt := range tests {
		for _, driver := range tt.drivers {
			t.Run(tt.name+" "+string(driver), func(t *testing.T) {
				expected := tt.expected
				if expected == "" {
					expected = tt.query
				}
				cleanQuery, isValid := sanitizeAndValidateQuery(tt.query, driver)
				assert.True(t, isValid)
				assert.Equal(t, expected, cleanQuery)
			})
		}
	}
}

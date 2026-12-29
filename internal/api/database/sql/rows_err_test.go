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
	"context"
	"database/sql"
	"database/sql/driver"
	"encoding/json"
	"errors"
	"io"
	"testing"

	"github.com/perses/perses/internal/api/interface/v1/project"
	modelV1 "github.com/perses/perses/pkg/model/api/v1"
	"github.com/stretchr/testify/assert"
)

// errAfterRows is returned by the fake driver once it has sent its rows, like a connection lost in the middle of a result.
var errAfterRows = errors.New("connection lost while reading the rows")

// failingDriver is a database/sql driver whose queries return the given rows, then fail with errAfterRows.
type failingDriver struct{ rows []string }

func (d failingDriver) Open(string) (driver.Conn, error) { return failingConn(d), nil }

// Connect and Driver implement driver.Connector, so the driver can be used without registering it.
func (d failingDriver) Connect(context.Context) (driver.Conn, error) { return failingConn(d), nil }
func (d failingDriver) Driver() driver.Driver                        { return d }

type failingConn failingDriver

func (c failingConn) Prepare(string) (driver.Stmt, error) { return failingStmt(c), nil }
func (c failingConn) Close() error                        { return nil }
func (c failingConn) Begin() (driver.Tx, error)           { return nil, errors.New("not supported") }

type failingStmt failingConn

func (s failingStmt) Close() error  { return nil }
func (s failingStmt) NumInput() int { return -1 }
func (s failingStmt) Exec([]driver.Value) (driver.Result, error) {
	return nil, errors.New("not supported")
}
func (s failingStmt) Query([]driver.Value) (driver.Rows, error) {
	return &failingRows{rows: s.rows}, nil
}

type failingRows struct {
	rows []string
	next int
}

func (r *failingRows) Columns() []string { return []string{colDoc} }
func (r *failingRows) Close() error      { return nil }
func (r *failingRows) Next(dest []driver.Value) error {
	if r.next < len(r.rows) {
		dest[0] = r.rows[r.next]
		r.next++
		return nil
	}
	if r.next == len(r.rows) {
		r.next++
		return errAfterRows
	}
	return io.EOF
}

func newFailingDAO(t *testing.T, rows ...string) *DAO {
	db := sql.OpenDB(failingDriver{rows: rows})
	t.Cleanup(func() { _ = db.Close() })
	return &DAO{DB: db, SchemaName: "perses"}
}

func TestDAOReturnsTheErrorOfTheRows(t *testing.T) {
	t.Run("get", func(t *testing.T) {
		dao := newFailingDAO(t)
		err := dao.Get(modelV1.KindProject, &modelV1.Metadata{Name: "perses"}, &modelV1.Project{})
		assert.ErrorIs(t, err, errAfterRows)
	})
	t.Run("query", func(t *testing.T) {
		dao := newFailingDAO(t, `{"kind":"Project","metadata":{"name":"perses"},"spec":{}}`)
		var projects []*modelV1.Project
		err := dao.Query(&project.Query{}, &projects)
		assert.ErrorIs(t, err, errAfterRows)
	})
	t.Run("stream", func(t *testing.T) {
		dao := newFailingDAO(t, `{"kind":"Project","metadata":{"name":"perses"},"spec":{}}`)
		raw := make(chan json.RawMessage, 2)
		err := dao.StreamRaw(&project.Query{}, raw)
		assert.ErrorIs(t, err, errAfterRows)
	})
	t.Run("upsert", func(t *testing.T) {
		// exists() must not read the failure as "the resource does not exist".
		dao := newFailingDAO(t)
		err := dao.Upsert(&modelV1.Project{Kind: modelV1.KindProject, Metadata: modelV1.Metadata{Name: "perses"}})
		assert.ErrorIs(t, err, errAfterRows)
	})
	t.Run("latest update time", func(t *testing.T) {
		dao := newFailingDAO(t)
		_, err := dao.GetLatestUpdateTime([]modelV1.Kind{modelV1.KindProject})
		assert.ErrorIs(t, err, errAfterRows)
	})
}

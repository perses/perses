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

package core

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/labstack/echo/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// bindTarget has a field that only an XML body can set: it has no query or form tag, and JSON ignores it.
type bindTarget struct {
	Name   string   `query:"name" form:"name" json:"name"`
	Hidden []string `json:"-"`
}

func newBindContext(method, target, contentType, body string) *echo.Context {
	req := httptest.NewRequest(method, target, strings.NewReader(body))
	if len(contentType) > 0 {
		req.Header.Set(echo.HeaderContentType, contentType)
	}
	return echo.New().NewContext(req, httptest.NewRecorder())
}

func TestBinder_Bind_RefusesXMLBody(t *testing.T) {
	testSuite := []struct {
		name          string
		method        string
		contentType   string
		contentLength int64
	}{
		{name: "application/xml in a GET", method: http.MethodGet, contentType: echo.MIMEApplicationXML},
		{name: "text/xml in a GET", method: http.MethodGet, contentType: echo.MIMETextXML},
		{name: "xml with a charset", method: http.MethodPost, contentType: echo.MIMEApplicationXMLCharsetUTF8},
		{name: "xml in uppercase", method: http.MethodPost, contentType: "Application/XML"},
		// A chunked body has an unknown length: echo still decodes it.
		{name: "xml of unknown length", method: http.MethodPost, contentType: echo.MIMEApplicationXML, contentLength: -1},
	}
	for _, test := range testSuite {
		t.Run(test.name, func(t *testing.T) {
			ctx := newBindContext(test.method, "/?name=query", test.contentType, `<bindTarget><Hidden>forbidden</Hidden></bindTarget>`)
			if test.contentLength != 0 {
				ctx.Request().ContentLength = test.contentLength
			}
			target := &bindTarget{}

			err := (&binder{}).Bind(ctx, target)

			var httpErr *echo.HTTPError
			require.ErrorAs(t, err, &httpErr)
			assert.Equal(t, http.StatusUnsupportedMediaType, httpErr.Code)
			assert.Empty(t, target.Hidden)
		})
	}
}

func TestBinder_Bind_IgnoresXMLContentTypeWithoutBody(t *testing.T) {
	ctx := newBindContext(http.MethodGet, "/?name=query", echo.MIMEApplicationXML, "")
	target := &bindTarget{}

	require.NoError(t, (&binder{}).Bind(ctx, target))
	assert.Equal(t, "query", target.Name)
}

func TestBinder_Bind_BindsJSONBody(t *testing.T) {
	ctx := newBindContext(http.MethodPost, "/", echo.MIMEApplicationJSON, `{"name":"json","Hidden":["forbidden"]}`)
	target := &bindTarget{}

	require.NoError(t, (&binder{}).Bind(ctx, target))
	assert.Equal(t, "json", target.Name)
	assert.Empty(t, target.Hidden)
}

func TestBinder_Bind_BindsFormBody(t *testing.T) {
	ctx := newBindContext(http.MethodPost, "/", echo.MIMEApplicationForm, "name=form&Hidden=forbidden")
	target := &bindTarget{}

	require.NoError(t, (&binder{}).Bind(ctx, target))
	assert.Equal(t, "form", target.Name)
	assert.Empty(t, target.Hidden)
}

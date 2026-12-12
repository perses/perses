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

package toolbox

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/labstack/echo/v5"
	"github.com/stretchr/testify/assert"
)

func TestIsJSONContentType(t *testing.T) {
	testSuite := []struct {
		name        string
		contentType string
		expected    bool
	}{
		{name: "no content type", contentType: "", expected: false},
		{name: "json", contentType: echo.MIMEApplicationJSON, expected: true},
		{name: "json with a charset", contentType: "application/json; charset=utf-8", expected: true},
		{name: "xml", contentType: echo.MIMEApplicationXML, expected: false},
		// echo decodes the body as XML: only the media type, before the parameters, chooses the decoder.
		{name: "xml with json in a parameter", contentType: "application/xml; x=application/json", expected: false},
		{name: "text with json in a parameter", contentType: "text/plain; application/json", expected: false},
	}
	for _, test := range testSuite {
		t.Run(test.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodPost, "/", nil)
			req.Header.Set(echo.HeaderContentType, test.contentType)
			ctx := echo.New().NewContext(req, httptest.NewRecorder())
			assert.Equal(t, test.expected, isJSONContentType(ctx))
		})
	}
}

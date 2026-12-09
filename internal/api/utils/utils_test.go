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

package utils

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestRequestMediaType(t *testing.T) {
	testSuite := []struct {
		name        string
		contentType string
		expected    string
	}{
		{name: "no content type", contentType: "", expected: ""},
		{name: "media type alone", contentType: "application/json", expected: "application/json"},
		{name: "parameters are removed", contentType: "application/json; charset=utf-8", expected: "application/json"},
		{name: "spaces are trimmed and case is lowered", contentType: " Application/XML ;charset=utf-8", expected: "application/xml"},
		{name: "a parameter can't change the media type", contentType: "application/xml; x=application/json", expected: "application/xml"},
	}
	for _, test := range testSuite {
		t.Run(test.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/", nil)
			req.Header.Set("Content-Type", test.contentType)
			assert.Equal(t, test.expected, RequestMediaType(req))
		})
	}
}

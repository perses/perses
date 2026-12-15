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

	"github.com/labstack/echo/v5"
	"github.com/perses/perses/internal/api/utils"
)

// binder is the echo.Binder of the API. It refuses the XML request bodies, then binds like echo.DefaultBinder.
//
// The API reads JSON bodies (and form bodies in some authentication endpoints), but echo.DefaultBinder also decodes
// an XML body, whatever the HTTP method. encoding/xml sets the exported fields by their Go name when they have no XML tag:
// an XML body could set the fields of a query that have no query tag, and it would fill a resource without the
// validation done when the resource is decoded from JSON.
type binder struct {
	echo.DefaultBinder
}

func (b *binder) Bind(c *echo.Context, target any) error {
	req := c.Request()
	// Like echo.BindBody, a body of unknown length (-1) is read.
	if req.ContentLength != 0 {
		switch utils.RequestMediaType(req) {
		case echo.MIMEApplicationXML, echo.MIMETextXML:
			return echo.NewHTTPError(http.StatusUnsupportedMediaType, "unsupported media type: XML request bodies are not supported, send JSON")
		}
	}
	return b.DefaultBinder.Bind(c, target)
}

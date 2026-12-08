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

//go:build integration

package api

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gavv/httpexpect/v2"
	"github.com/labstack/echo/v5"
	"github.com/perses/perses/internal/api/dependency"
	e2eframework "github.com/perses/perses/internal/api/e2e/framework"
	"github.com/perses/perses/internal/api/utils"
	"github.com/perses/perses/pkg/model/api"
)

// An XML body would set the fields of a query that have no query tag (like NamePrefix, by its Go name), and it would
// fill a resource without the validation done when the resource is decoded from JSON.

func TestListWithXMLBodyIsRefused(t *testing.T) {
	e2eframework.WithServer(t, func(_ *httptest.Server, expect *httpexpect.Expect, manager dependency.Manager) []api.Entity {
		demoDashboard := e2eframework.NewDashboard(t, "perses", "Demo")
		persesProject := e2eframework.NewProject("perses")
		e2eframework.CreateAndWaitUntilEntitiesExist(t, manager.Persistence(), persesProject, demoDashboard)

		expect.GET(fmt.Sprintf("%s/%s/%s/%s", utils.APIV1Prefix, utils.PathProject, persesProject.GetMetadata().GetName(), utils.PathDashboard)).
			WithHeader(echo.HeaderContentType, echo.MIMEApplicationXML).
			WithBytes([]byte(`<Query><NamePrefix>unknown</NamePrefix></Query>`)).
			Expect().
			Status(http.StatusBadRequest)

		return []api.Entity{persesProject, demoDashboard}
	})
}

func TestCreateDashboardWithXMLBodyIsRefused(t *testing.T) {
	e2eframework.WithServer(t, func(_ *httptest.Server, expect *httpexpect.Expect, manager dependency.Manager) []api.Entity {
		persesProject := e2eframework.NewProject("perses")
		e2eframework.CreateAndWaitUntilEntityExists(t, manager.Persistence(), persesProject)

		// The parameter mentions application/json, but echo decodes the body as XML: the media type alone chooses the decoder.
		expect.POST(fmt.Sprintf("%s/%s/%s/%s", utils.APIV1Prefix, utils.PathProject, persesProject.GetMetadata().GetName(), utils.PathDashboard)).
			WithHeader(echo.HeaderContentType, "application/xml; x=application/json").
			WithBytes([]byte(`<Dashboard><Kind>Dashboard</Kind><Metadata><Name>xml</Name><Project>perses</Project></Metadata></Dashboard>`)).
			Expect().
			Status(http.StatusUnsupportedMediaType)

		return []api.Entity{persesProject}
	})
}

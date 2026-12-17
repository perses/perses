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

package diff

import (
	"testing"

	"github.com/perses/perses/internal/cli/config"
	"github.com/perses/perses/internal/cli/file"
	cmdTest "github.com/perses/perses/internal/cli/test"
	"github.com/perses/perses/pkg/client/api"
	clientV1 "github.com/perses/perses/pkg/client/api/v1"
	fakeapi "github.com/perses/perses/pkg/client/fake/api"
	"github.com/perses/perses/pkg/client/perseshttp"
	modelV1 "github.com/perses/perses/pkg/model/api/v1"
)

// sameDashboardClient is a fake API client whose dashboards are exactly the ones of the given file.
type sameDashboardClient struct {
	api.ClientInterface
	file string
}

func (c *sameDashboardClient) V1() clientV1.ClientInterface {
	return &sameDashboardV1Client{ClientInterface: c.ClientInterface.V1(), file: c.file}
}

type sameDashboardV1Client struct {
	clientV1.ClientInterface
	file string
}

func (c *sameDashboardV1Client) Dashboard(_ string) clientV1.DashboardInterface {
	return &sameDashboard{file: c.file}
}

type sameDashboard struct {
	clientV1.DashboardInterface
	file string
}

func (d *sameDashboard) Get(name string) (*modelV1.Dashboard, error) {
	entities, err := file.UnmarshalEntitiesFromFile(d.file)
	if err != nil {
		return nil, err
	}
	for _, entity := range entities {
		if dashboard, ok := entity.(*modelV1.Dashboard); ok && dashboard.Metadata.Name == name {
			return dashboard, nil
		}
	}
	return nil, perseshttp.RequestNotFoundError
}

func TestDiffCMD(t *testing.T) {
	outputFolder := t.TempDir()
	sameDashboardFile := "../../../test/sample_resources/dashboard_without_project.json"
	testSuite := []cmdTest.Suite{
		{
			Title:           "empty args",
			Args:            []string{},
			IsErrorExpected: true,
			ExpectedMessage: "you are not connected to any API",
		},
		{
			Title:           "no dashboard",
			Args:            []string{},
			APIClient:       fakeapi.New(),
			Config:          config.Config{Dac: config.Dac{OutputFolder: "./emptybuild"}},
			IsErrorExpected: true,
			ExpectedMessage: "no dashboard found to create the diff",
		},
		{
			Title:                "diff a dashboard without project in the project of the config",
			Args:                 []string{"-f", "../../../test/sample_resources/dashboard_without_project.json"},
			APIClient:            fakeapi.New(),
			Config:               config.Config{Project: "perses", Dac: config.Dac{OutputFolder: outputFolder}},
			IsErrorExpected:      false,
			ExpectedRegexMessage: `^- project: perses\n  dashboard: node_exporter\n  status: UPDATED\n  diff: \S*perses-node_exporter\.diff`,
		},
		{
			Title:                "diff a dashboard without project in the project of the flag",
			Args:                 []string{"-f", "../../../test/sample_resources/dashboard_without_project.json", "--project", "testing"},
			APIClient:            fakeapi.New(),
			Config:               config.Config{Project: "perses", Dac: config.Dac{OutputFolder: outputFolder}},
			IsErrorExpected:      false,
			ExpectedRegexMessage: `^- project: testing\n  dashboard: node_exporter\n  status: UPDATED\n  diff: \S*testing-node_exporter\.diff`,
		},
		{
			Title:                "diff a dashboard identical to the one of the API",
			Args:                 []string{"-f", sameDashboardFile},
			APIClient:            &sameDashboardClient{ClientInterface: fakeapi.New(), file: sameDashboardFile},
			Config:               config.Config{Project: "perses", Dac: config.Dac{OutputFolder: outputFolder}},
			IsErrorExpected:      false,
			ExpectedRegexMessage: `^- project: perses\n  dashboard: node_exporter\n  status: UNCHANGED\s*$`,
		},
	}
	cmdTest.ExecuteSuiteTest(t, NewCMD, testSuite)
}

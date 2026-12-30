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
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path"

	"github.com/kylelemons/godebug/diff"
	persesCMD "github.com/perses/perses/internal/cli/cmd"
	"github.com/perses/perses/internal/cli/config"
	"github.com/perses/perses/internal/cli/file"
	"github.com/perses/perses/internal/cli/opt"
	"github.com/perses/perses/internal/cli/output"
	"github.com/perses/perses/internal/cli/resource"
	"github.com/perses/perses/pkg/client/api"
	"github.com/perses/perses/pkg/client/perseshttp"
	modelV1 "github.com/perses/perses/pkg/model/api/v1"
	"github.com/sirupsen/logrus"
	"github.com/spf13/cobra"
)

const statusNew = "NEW"
const statusUpdated = "UPDATED"
const statusUnchanged = "UNCHANGED"
const statusError = "ERROR"

type diffResult struct {
	Project   string `json:"project" yaml:"project"`
	Dashboard string `json:"dashboard" yaml:"dashboard"`
	Status    string `json:"status" yaml:"status"`
	Diff      string `json:"diff,omitempty" yaml:"diff,omitempty"`
}

func marshalIndent(dashboard *modelV1.Dashboard) ([]byte, error) {
	return json.MarshalIndent(dashboard.Spec, "", "  ")
}

// dashboardDiff returns the diff between the spec of the two dashboards, or an empty string if they are the same.
func dashboardDiff(previous, after *modelV1.Dashboard) (string, error) {
	previousJSON, err := marshalIndent(previous)
	if err != nil {
		return "", err
	}
	afterJSON, err := marshalIndent(after)
	if err != nil {
		return "", err
	}
	if bytes.Equal(previousJSON, afterJSON) {
		return "", nil
	}
	return diff.Diff(string(previousJSON), string(afterJSON)), nil
}

type option struct {
	persesCMD.Option
	opt.ProjectOption
	opt.FileOption
	opt.DirectoryOption
	opt.OutputOption
	writer     io.Writer
	errWriter  io.Writer
	apiClient  api.ClientInterface
	dashboards []*modelV1.Dashboard
}

func (o *option) Complete(args []string) error {
	if len(args) > 0 {
		return fmt.Errorf("no args are supported by the command 'dac diff'")
	}
	if len(o.Directory) == 0 && len(o.File) == 0 {
		o.Directory = config.Global.Dac.OutputFolder
		if len(o.Directory) == 0 {
			return fmt.Errorf("you need to set the flag --directory or --file or to set the output folder for the 'dac' command")
		}
	}
	// If no particular project has been specified through a flag, let's grab the one defined in the CLI config.
	// Like for the command 'apply', we don't use the Complete method of the ProjectOption
	// because the project can also come from the metadata of each dashboard.
	if len(o.Project) == 0 {
		o.Project = config.Global.Project
	}
	apiClient, err := config.Global.GetAPIClient()
	if err != nil {
		return err
	}
	o.apiClient = apiClient
	return o.setDashboards()
}

func (o *option) Validate() error {
	return nil
}

func (o *option) Execute() error {
	// Create the output folder (+ any parent folder if applicable) where to store the diff files
	err := os.MkdirAll(config.Global.Dac.OutputFolder, 0750)
	if err != nil {
		return fmt.Errorf("error creating the output folder: %v", err)
	}

	var result []diffResult
	for _, updatedDashboard := range o.dashboards {
		project := resource.GetProject(updatedDashboard.GetMetadata(), o.Project)
		status, filePath := o.processDashboardDiff(updatedDashboard, project)

		result = append(result, diffResult{
			Dashboard: updatedDashboard.Metadata.Name,
			Project:   project,
			Status:    status,
			Diff:      filePath,
		})

		if filePath != "" {
			logrus.Infof("%s successfully generated", filePath)
		}
	}

	return output.Handle(o.writer, o.Output, result)
}

func (o *option) processDashboardDiff(updatedDashboard *modelV1.Dashboard, project string) (string, string) {
	currentDashboard, err := o.apiClient.V1().Dashboard(project).Get(updatedDashboard.Metadata.Name)
	if err != nil {
		if errors.Is(err, perseshttp.RequestNotFoundError) {
			logrus.Infof("No dashboard %s found in project %s, skipping diff generation", updatedDashboard.Metadata.Name, project)
			return statusNew, ""
		}
		logrus.WithError(err).Errorf("Unknown error while fetching dashboard %s in project %s", updatedDashboard.Metadata.Name, project)
		return statusError, ""
	}

	diff, err := dashboardDiff(currentDashboard, updatedDashboard)
	if err != nil {
		logrus.WithError(err).Warningf("Diff generation failed for dashboard %s in project %s", updatedDashboard.Metadata.Name, project)
		return statusError, ""
	}
	if len(diff) == 0 {
		logrus.Infof("No change for dashboard %s in project %s, skipping diff generation", updatedDashboard.Metadata.Name, project)
		return statusUnchanged, ""
	}

	filePath := path.Join(config.Global.Dac.OutputFolder, fmt.Sprintf("%s-%s.diff", project, currentDashboard.Metadata.Name))
	if err := os.WriteFile(filePath, []byte(diff), 0644); err != nil { // nolint: gosec
		logrus.WithError(err).Warningf("Unable to write the diff file for dashboard %s in project %s", updatedDashboard.Metadata.Name, project)
		return statusError, ""
	}

	return statusUpdated, filePath
}

func (o *option) setDashboards() error {
	entities, err := file.UnmarshalEntities(o.File, o.Directory)
	if err != nil {
		return err
	}
	for _, e := range entities {
		if e.GetKind() == string(modelV1.KindDashboard) {
			o.dashboards = append(o.dashboards, e.(*modelV1.Dashboard))
		}
	}
	if len(o.dashboards) == 0 {
		return fmt.Errorf("no dashboard found to create the diff")
	}
	return nil
}

func (o *option) SetWriter(writer io.Writer) {
	o.writer = writer
}

func (o *option) SetErrWriter(errWriter io.Writer) {
	o.errWriter = errWriter
}

func NewCMD() *cobra.Command {
	o := &option{}
	cmd := &cobra.Command{
		Use:   "diff (-f [FILENAME] | -d [DIRECTORY_NAME])",
		Short: "Generate diff(s) between online dashboard(s) and local one(s)",
		Example: `
percli dac diff -d ./build
`,
		RunE: func(cmd *cobra.Command, args []string) error {
			return persesCMD.Run(o, cmd, args)
		},
	}
	opt.AddProjectFlags(cmd, &o.ProjectOption)
	opt.AddFileFlags(cmd, &o.FileOption)
	opt.AddDirectoryFlags(cmd, &o.DirectoryOption)
	return cmd
}

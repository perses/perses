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
	"strings"

	"github.com/labstack/echo/v5"
	"github.com/perses/perses/pkg/model/api"
	v1 "github.com/perses/perses/pkg/model/api/v1"
)

const (
	ParamDashboard         = "dashboard"
	ParamName              = "name"
	ParamProject           = "project"
	APIPrefix              = "/api"
	PathAuth               = "auth"
	PathAuthProviders      = "auth/providers"
	PathLogin              = "login"
	PathCallback           = "callback"
	PathLogout             = "logout"
	PathRefresh            = "refresh"
	PathDeviceCode         = "device/code"
	PathToken              = "token"
	AuthnKindNative        = "native"
	AuthnKindOIDC          = "oidc"
	AuthnKindOAuth         = "oauth"
	AuthnKindKubernetes    = "kubernetes"
	APIV1Prefix            = "/api/v1"
	PathDashboard          = "dashboards"
	PathDatasource         = "datasources"
	PathEphemeralDashboard = "ephemeraldashboards"
	PathFolder             = "folders"
	PathGlobalDatasource   = "globaldatasources"
	PathGlobalRole         = "globalroles"
	PathGlobalRoleBinding  = "globalrolebindings"
	PathGlobalSecret       = "globalsecrets"
	PathGlobalVariable     = "globalvariables"
	PathProject            = "projects"
	PathRole               = "roles"
	PathRoleBinding        = "rolebindings"
	PathSchemas            = "schemas"
	PathSecret             = "secrets"
	PathUnsaved            = "unsaved"
	PathUser               = "users"
	PathPermissions        = "permissions"
	PathCurrentUser        = "user"
	PathVariable           = "variables"
	PathView               = "view"
	PathWhoAmI             = "whoami"
	PathSearch             = "search"
	ContextKeyAnonymous    = "anonymous"
)

const MetricNamespace = "perses"

// ProjectResourcePathList is containing the list of the resource path that is part of a project.
var ProjectResourcePathList = []string{
	PathDashboard, PathEphemeralDashboard, PathDatasource, PathFolder, PathRole, PathRoleBinding, PathSecret, PathVariable,
}

func GetNameParameter(ctx *echo.Context) string {
	return ctx.Param(ParamName)
}

func GetProjectParameter(ctx *echo.Context) string {
	return ctx.Param(ParamProject)
}

func IsAnonymous(ctx interface{ Get(key string) any }) bool {
	// When there is an anonymous endpoint, the user is not set in the context.
	// During the authorization process, this is something that must be considered.
	value := ctx.Get(ContextKeyAnonymous)
	if value == nil {
		return false
	}
	return value.(bool)
}

// GetMetadataProject Retrieve project from entity metadata
func GetMetadataProject(metadata api.Metadata) string {
	if projectMetadata, ok := metadata.(*v1.ProjectMetadata); ok {
		return projectMetadata.Project
	}
	return ""
}

// RequestMediaType returns the media type of the request body, without its parameters and in lowercase: for example
// "application/json" for "Application/JSON; charset=utf-8". echo chooses the decoder of the body from the media type
// alone, so the parameters must never be used to decide how a body is read.
func RequestMediaType(req *http.Request) string {
	mediaType, _, _ := strings.Cut(req.Header.Get(echo.HeaderContentType), ";")
	return strings.ToLower(strings.TrimSpace(mediaType))
}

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

package v1

// Match Go's strings.ToLower: dotted capital I lowers to i, but long s does not lower to s.
#Kind: =~"(?i)^(Dashboard|Datasource|EphemeralDashboard|Folder|GlobalDatasource|GlobalRole|GlobalRoleB[i\u0130]nd[i\u0130]ng|GlobalSecret|GlobalVar[i\u0130]able|Project|Role|RoleB[i\u0130]nd[i\u0130]ng|Secret|User|Var[i\u0130]able)$" & !~"\u017f"

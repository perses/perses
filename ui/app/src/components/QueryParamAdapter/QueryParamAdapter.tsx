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

import type { NavigateFunction } from 'react-router-dom';
import { useNavigate } from 'react-router-dom';
import type { QueryParamAdapter as Adapter, QueryParamAdapterComponent } from 'use-query-params';
import { ReactRouter6Adapter } from 'use-query-params/adapters/react-router-6';

function preventScrollReset(adapter: Adapter, navigate: NavigateFunction): Adapter {
  return {
    // Keep it as a getter: it has to return the latest location, even between two renders.
    get location() {
      return adapter.location;
    },
    replace: ({ search, state }) => navigate(search || '?', { replace: true, state, preventScrollReset: true }),
    push: ({ search, state }) => navigate(search || '?', { state, preventScrollReset: true }),
  };
}

/**
 * Query params hold the state of the current page (variables, time range, ...), so updating them must not
 * make <ScrollRestoration /> scroll back to the top, as it does for a navigation to another page.
 */
export const QueryParamAdapter: QueryParamAdapterComponent = ({ children }) => {
  const navigate = useNavigate();

  return <ReactRouter6Adapter>{(adapter) => children(preventScrollReset(adapter, navigate))}</ReactRouter6Adapter>;
};

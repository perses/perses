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

import type { FolderResource } from '@perses-dev/client';
import type { ReactElement } from 'react';

import { FolderBrowser } from './FolderBrowser';
import { resolveFolderItems } from './folderPathUtil';

interface FolderViewContentProps {
  folder: FolderResource;
  projectName: string;
  encodedNestedPath: string;
}

export const FolderViewContent = ({ folder, encodedNestedPath, projectName }: FolderViewContentProps): ReactElement => {
  if (!encodedNestedPath) {
    return <FolderBrowser folder={folder} projectName={projectName} />;
  }

  const resolvedPath = resolveFolderItems(folder.spec.items ?? [], encodedNestedPath);

  if (!resolvedPath.path) {
    return (
      <FolderBrowser
        folder={folder}
        projectName={projectName}
        resolvedPath={{
          path: resolvedPath.deepestExistingPath ?? [],
        }}
        notFoundPath={encodedNestedPath}
      />
    );
  }

  return <FolderBrowser folder={folder} projectName={projectName} resolvedPath={resolvedPath} />;
};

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

import { CircularProgress, Stack } from '@mui/material';
import type { ReactElement } from 'react';
import { Navigate, useLocation, useParams } from 'react-router-dom';

import { useFolder } from '../../../model/folder-client';
import { parseFolderPath } from './folderPathUtil';
import { FolderViewContent } from './FolderViewContent';
import { FolderViewException } from './FolderViewException';

const FolderView = (): ReactElement => {
  const { projectName, rootFolder } = useParams();
  const { pathname } = useLocation();

  const { nestedPath: encodedNestedPath } = parseFolderPath(pathname);

  const {
    data: folder,
    isPending,
    isError,
    isFetching,
    error,
    refetch,
  } = useFolder(projectName ?? '', rootFolder ?? '', {
    enabled: Boolean(projectName && rootFolder),
    placeholderData: undefined,
  });

  // The route guarantees both parameters. This guard narrows their types.
  if (!projectName || !rootFolder) {
    const destination = projectName ? `/projects/${encodeURIComponent(projectName)}` : '/projects';
    return <Navigate to={destination} replace />;
  }

  if (isPending) {
    return (
      <Stack width="100%" minHeight="60vh" alignItems="center" justifyContent="center">
        <CircularProgress />
      </Stack>
    );
  }

  if (isError || !folder) {
    return (
      <FolderViewException
        error={error}
        isFetching={isFetching}
        projectName={projectName}
        refetch={refetch}
        rootFolder={rootFolder}
      />
    );
  }

  return <FolderViewContent folder={folder} projectName={projectName} encodedNestedPath={encodedNestedPath} />;
};

export default FolderView;

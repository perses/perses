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

import { Button, Stack, Typography } from '@mui/material';
import type { FolderResource, StatusError } from '@perses-dev/client';
import type { UseQueryResult } from '@tanstack/react-query';
import type { ReactElement } from 'react';
import { Link } from 'react-router-dom';

import { Breadcrumbs, HomeLinkCrumb } from '../../../components/breadcrumbs/breadcrumbs';
import PageHeader from '../../../components/page-header/PageHeader';
import { ProjectCrumb } from './ProjectCrumb';

export type FolderViewExceptionProps = Pick<
  UseQueryResult<FolderResource, StatusError>,
  'error' | 'isFetching' | 'refetch'
> & {
  projectName: string;
  rootFolder: string;
};

const HTTP_STATUS = {
  NOT_FOUND: 404,
  FORBIDDEN: 403,
} as const;

export const FolderViewException = (props: FolderViewExceptionProps): ReactElement => {
  const { error, isFetching, projectName, rootFolder, refetch } = props;

  const status = error?.status;
  const isNotFound = status === HTTP_STATUS.NOT_FOUND;
  const isForbidden = status === HTTP_STATUS.FORBIDDEN;

  const projectUrl = `/projects/${encodeURIComponent(projectName)}`;

  let title = '';
  let description = '';

  if (isNotFound) {
    title = 'Folder not found';
    description = `The folder "${rootFolder}" could not be found.`;
  } else if (isForbidden) {
    title = 'Access denied';
    description = 'You do not have permission to access this folder.';
  } else {
    title = 'Unable to load folder';
    description = 'Please try again.';
  }

  const message = isNotFound || isForbidden ? description : error?.message || description;

  return (
    <Stack
      spacing={2.5}
      sx={{
        width: '100%',
        minWidth: 0,
        minHeight: 0,
        flex: 1,
        boxSizing: 'border-box',
        px: { xs: 1, md: 2 },
        pt: 1.5,
      }}
    >
      <PageHeader
        title={title}
        sx={{ '& h1': { width: '100%', textAlign: 'center' } }}
        breadcrumb={
          <Breadcrumbs id="breadcrumbs">
            <HomeLinkCrumb />
            <ProjectCrumb projectName={projectName} />
          </Breadcrumbs>
        }
      />

      <Stack minHeight="200px" alignItems="center" justifyContent="center" spacing={2}>
        <Typography color="text.secondary" textAlign="center">
          {message}
        </Typography>

        <Stack direction="row" spacing={2}>
          {!isNotFound && !isForbidden && (
            <Button
              variant="contained"
              disabled={isFetching}
              onClick={() => {
                refetch();
              }}
            >
              {isFetching ? 'Retrying...' : 'Retry'}
            </Button>
          )}

          <Button variant="outlined" component={Link} to={projectUrl}>
            Back to project
          </Button>
        </Stack>
      </Stack>
    </Stack>
  );
};

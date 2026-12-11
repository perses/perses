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

import { Typography, Stack, Button } from '@mui/material';
import type { ReactElement } from 'react';
import { Link } from 'react-router-dom';

import { parseFolderPath } from './folderPathUtil';

export interface PathNotFoundProps {
  path: string;
  parentName: string;
  parentUrl: string;
}

export const PathNotFound = ({ path, parentName, parentUrl }: PathNotFoundProps): ReactElement => {
  const parentDepth = parseFolderPath(parentUrl).nestedPath.split('/').filter(Boolean).length;

  const missingSegment = path.split('/').filter(Boolean)[parentDepth] ?? path;

  let missingName = missingSegment;

  try {
    missingName = decodeURIComponent(missingSegment);
  } catch {
    // Preserve the original segment if encoding is malformed.
  }

  return (
    <Stack width="100%" minHeight="200px" alignItems="center" justifyContent="center" spacing={2}>
      <Typography variant="subtitle1" component="h2" fontWeight={600}>
        Path not found
      </Typography>
      <Typography color="text.secondary">
        {parentName} has no folder named &quot;{missingName}&quot;.
      </Typography>

      <Button component={Link} to={parentUrl} variant="outlined">
        Back to {parentName}
      </Button>
    </Stack>
  );
};

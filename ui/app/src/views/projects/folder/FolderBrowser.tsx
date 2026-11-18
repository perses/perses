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

import { Box, Button, Collapse, Stack, useTheme } from '@mui/material';
import { useMediaQuery } from '@mui/system';
import type { FolderResource } from '@perses-dev/client';
import ChevronDownIcon from 'mdi-material-ui/ChevronDown';
import ChevronRightIcon from 'mdi-material-ui/ChevronRight';
import { useState } from 'react';
import type { ReactElement } from 'react';

import PageHeader from '../../../components/page-header/PageHeader';
import { FolderBreadcrumbs } from './FolderBreadcrumbs';
import { FolderContents } from './FolderContents';
import { getFolderUrl } from './folderPathUtil';
import { FolderTree } from './FolderTree';
import type { ResolvedPath } from './model';
import { PathNotFound } from './PathNotFound';

export interface FolderBrowserProps {
  folder: FolderResource;
  projectName: string;
  resolvedPath?: ResolvedPath;
  notFoundPath?: string;
}

export const FolderBrowser = ({
  folder,
  projectName,
  resolvedPath,
  notFoundPath,
}: FolderBrowserProps): ReactElement => {
  const theme = useTheme();
  const isMobile = useMediaQuery(theme.breakpoints.down('md'));
  const [mobileTreeOpen, setMobileTreeOpen] = useState(false);

  const [toggled, setToggle] = useState<ReadonlyMap<string, boolean>>(() => new Map());

  const activePaths = new Set<string>();

  const pathSegments: string[] = [];
  for (const item of resolvedPath?.path ?? []) {
    pathSegments.push(item.name);
    activePaths.add(getFolderUrl(projectName, folder.metadata.name, pathSegments));
  }

  const isPathExpanded = (pathUrl: string): boolean => {
    return toggled.get(pathUrl) ?? activePaths.has(pathUrl);
  };

  const toggleFolder = (pathUrl: string): void => {
    setToggle((prev) => {
      const next = new Map(prev);
      const isExpanded = prev.get(pathUrl) ?? activePaths.has(pathUrl);
      next.set(pathUrl, !isExpanded);
      return next;
    });
  };

  const selectedFolder = resolvedPath?.path?.at(-1);
  const items = selectedFolder ? (selectedFolder.items ?? []) : (folder.spec.items ?? []);

  const parentName = selectedFolder?.name ?? folder.spec.display?.name ?? folder.metadata.name;
  const parentUrl = getFolderUrl(projectName, folder.metadata.name, pathSegments);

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
        breadcrumb={
          <FolderBreadcrumbs
            projectName={projectName}
            rootFolder={folder.metadata.name}
            rootDisplayName={folder.spec.display?.name ?? folder.metadata.name}
            path={resolvedPath?.path ?? []}
          />
        }
        title={parentName}
      />
      <Box
        sx={{
          display: 'flex',
          flexDirection: { xs: 'column', md: 'row' },
          width: '100%',
          minWidth: 0,
          minHeight: 0,
          flex: 1,
        }}
      >
        <Box
          component="nav"
          aria-label="Folders"
          sx={{
            width: { xs: '100%', md: 280, lg: 320, xl: 380 },
            flexShrink: 0,
            minWidth: 0,
            overflow: { xs: 'visible', md: 'auto' },
            borderRight: { xs: 0, md: 1 },
            borderBottom: { xs: 1, md: 0 },
            borderColor: 'divider',
            p: 2,
          }}
        >
          {isMobile && (
            <Button
              fullWidth
              onClick={() => setMobileTreeOpen((prev) => !prev)}
              aria-expanded={mobileTreeOpen}
              aria-controls="folder-tree"
              startIcon={mobileTreeOpen ? <ChevronDownIcon /> : <ChevronRightIcon />}
              sx={{ justifyContent: 'flex-start' }}
            >
              Folders
            </Button>
          )}
          <Collapse id="folder-tree" in={!isMobile || mobileTreeOpen}>
            <FolderTree
              isPathExpanded={isPathExpanded}
              toggleFolder={toggleFolder}
              targetPath={resolvedPath}
              projectName={projectName}
              folder={folder}
            />
          </Collapse>
        </Box>
        <Box sx={{ flex: 1, minWidth: 0, p: 2, width: '100%' }}>
          {notFoundPath !== undefined ? (
            <PathNotFound path={notFoundPath} parentName={parentName} parentUrl={parentUrl} />
          ) : (
            <FolderContents
              items={items}
              rootFolder={folder.metadata.name}
              projectName={projectName}
              folderPath={pathSegments}
            />
          )}
        </Box>
      </Box>
    </Stack>
  );
};

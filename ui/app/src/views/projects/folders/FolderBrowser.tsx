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
import type { FolderResource } from '@perses-dev/client';
import { getResourceDisplayName } from '@perses-dev/components';
import ChevronDownIcon from 'mdi-material-ui/ChevronDown';
import ChevronRightIcon from 'mdi-material-ui/ChevronRight';
import { useMemo, useState } from 'react';
import type { ReactElement } from 'react';

import PageHeader from '../../../components/page-header/PageHeader';
import { useIsMobileSize } from '../../../utils/browser-size';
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
  const isMobile = useIsMobileSize();

  const [toggled, setToggle] = useState<ReadonlyMap<string, boolean>>(() => new Map());

  const pathSegments = useMemo(() => (resolvedPath?.path ?? []).map((item) => item.name), [resolvedPath]);

  const activePaths = new Set(
    pathSegments.map((_, index) => getFolderUrl(projectName, folder.metadata.name, pathSegments.slice(0, index + 1))),
  );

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

  const rootDisplayName = getResourceDisplayName(folder);
  const parentName = selectedFolder?.name ?? rootDisplayName;

  const parentUrl = getFolderUrl(projectName, folder.metadata.name, pathSegments);

  const [treeOpenedAt, setTreeOpenedAt] = useState<string>();

  const mobileTreeOpen = treeOpenedAt === parentUrl;

  const [revealedUrl, setRevealedUrl] = useState(parentUrl);

  if (revealedUrl !== parentUrl) {
    setRevealedUrl(parentUrl);
    setToggle((prev) => new Map([...prev].filter(([url]) => url === parentUrl || !activePaths.has(url))));
  }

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
            rootDisplayName={rootDisplayName}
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
            position: { md: 'sticky' },
            top: { md: 0 },
            alignSelf: { md: 'flex-start' },
            maxHeight: { md: '100vh' },
            width: { xs: '100%', md: 280, lg: 320, xl: 380 },
            flexShrink: 0,
            minWidth: 0,
            overflow: { xs: 'visible', md: 'auto' },
            borderRight: { xs: 0, md: `1px solid ${theme.palette.divider}` },
            borderBottom: { xs: `1px solid ${theme.palette.divider}`, md: 0 },
            p: 2,
          }}
        >
          {isMobile && (
            <Button
              fullWidth
              onClick={() => setTreeOpenedAt(mobileTreeOpen ? undefined : parentUrl)}
              aria-expanded={mobileTreeOpen}
              aria-controls="folder-tree"
              startIcon={mobileTreeOpen ? <ChevronDownIcon /> : <ChevronRightIcon />}
              sx={{ justifyContent: 'flex-start' }}
            >
              Folders
            </Button>
          )}
          <Collapse
            id="folder-tree"
            in={!isMobile || mobileTreeOpen}
            onEntered={(node: HTMLElement) => {
              if (isMobile) {
                node.querySelector<HTMLElement>('[aria-current="page"]')?.scrollIntoView({ block: 'nearest' });
              }
            }}
          >
            <FolderTree
              isPathExpanded={isPathExpanded}
              toggleFolder={toggleFolder}
              targetPath={resolvedPath}
              projectName={projectName}
              folder={folder}
            />
          </Collapse>
        </Box>
        <Box
          sx={{
            flex: 1,
            minWidth: 0,
            p: 2,
            width: '100%',
            borderLeft: { xs: 0, md: `1px solid ${theme.palette.divider}` },
          }}
        >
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

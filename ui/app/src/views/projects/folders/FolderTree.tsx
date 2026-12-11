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

import { Box, Stack, Typography, IconButton, ListItemButton, useTheme } from '@mui/material';
import type { FolderItem, FolderResource } from '@perses-dev/client';
import { getResourceDisplayName } from '@perses-dev/components';
import ChevronDownIcon from 'mdi-material-ui/ChevronDown';
import ChevronRightIcon from 'mdi-material-ui/ChevronRight';
import FolderOutlineIcon from 'mdi-material-ui/FolderOutline';
import type { ReactElement, ReactNode } from 'react';
import { Link } from 'react-router-dom';

import { useIsMobileSize } from '../../../utils/browser-size';
import { getFolderUrl } from './folderPathUtil';
import { compareFolderItems } from './folderSortUtil';
import type { ResolvedPath } from './model';
import { TruncatedNameTooltip } from './TruncatedNameTooltip';

export interface FolderTreeProps {
  folder: FolderResource;
  projectName: string;
  targetPath?: ResolvedPath;
  isPathExpanded: (url: string) => boolean;
  toggleFolder: (url: string) => void;
}

const CHEVRON_SIZE = { xs: 44, md: 30 };
const STACK_SPACING = { xs: 0.5, md: 0 };
const ITEM_BUTTON_MIN_HEIGHT = { xs: 44, md: 36 };

const scrollSelectedIntoView = (element: HTMLElement | null): void => {
  // Measure in the next frame, once the window scroll has settled.
  requestAnimationFrame(() => {
    const pane = element?.closest<HTMLElement>('nav');

    if (!element || !pane) {
      return;
    }

    const paneRect = pane.getBoundingClientRect();
    const visibleBottom = Math.min(paneRect.bottom, window.innerHeight);
    const { top, bottom } = element.getBoundingClientRect();

    if (bottom > visibleBottom) {
      pane.scrollTop += bottom - visibleBottom;
    } else if (top < paneRect.top) {
      pane.scrollTop -= paneRect.top - top;
    }
  });
};

interface FolderTreeItemsProps {
  items: FolderItem[];
  cursor: FolderItem[];
  depth: number;
  projectName: string;
  rootFolder: string;
  parentPath: readonly string[];
  isPathExpanded: (url: string) => boolean;
  toggleFolder: (url: string) => void;
  isMobile: boolean;
}

export const FolderTreeItems = ({
  items,
  cursor,
  depth,
  projectName,
  rootFolder,
  parentPath,
  isPathExpanded,
  toggleFolder,
  isMobile,
}: FolderTreeItemsProps): ReactNode => {
  const seen = new Map<string, number>();
  return (
    <Box component="ul" sx={{ listStyle: 'none', m: 0, p: 0 }}>
      {items
        .filter((item) => item.kind === 'Folder')
        .toSorted(compareFolderItems)
        .map((item) => {
          const path = [...parentPath, item.name];
          const url = getFolderUrl(projectName, rootFolder, path);

          // append an occurrence counter to repeated names
          const count = seen.get(item.name) ?? 0;
          seen.set(item.name, count + 1);
          const key = count === 0 ? url : `${url}#${count}`;

          const included = cursor[0] === item;
          const nextCursor = included ? cursor.slice(1) : [];
          const isSelected = included && cursor.length === 1;

          const isExpanded = isPathExpanded(url);
          const hasChildren = item.items?.some((child) => child.kind === 'Folder') ?? false;

          return (
            <Box component="li" key={key}>
              <Stack direction="row" alignItems="center" spacing={STACK_SPACING} sx={{ pl: depth * 2, minWidth: 0 }}>
                {hasChildren ? (
                  <IconButton
                    size="small"
                    onClick={() => {
                      toggleFolder(url);
                    }}
                    aria-label={isExpanded ? `Collapse ${item.name}` : `Expand ${item.name}`}
                    aria-expanded={isExpanded}
                    sx={{
                      width: CHEVRON_SIZE,
                      height: CHEVRON_SIZE,
                      flexShrink: 0,
                    }}
                  >
                    {isExpanded ? <ChevronDownIcon fontSize="small" /> : <ChevronRightIcon fontSize="small" />}
                  </IconButton>
                ) : (
                  <Box sx={{ width: CHEVRON_SIZE, flexShrink: 0 }} />
                )}
                <TruncatedNameTooltip title={item.name} placement={isMobile ? 'bottom-start' : 'right'}>
                  <ListItemButton
                    component={Link}
                    ref={isSelected && !isMobile ? scrollSelectedIntoView : undefined}
                    to={url}
                    selected={isSelected}
                    aria-current={isSelected ? 'page' : undefined}
                    sx={{
                      flex: 1,
                      minWidth: 0,
                      minHeight: ITEM_BUTTON_MIN_HEIGHT,
                      px: 0.5,
                      py: 0.5,
                      gap: 1,
                      borderRadius: 1,
                      '&.Mui-focusVisible': {
                        outline: (theme) => `2px solid ${theme.palette.primary.main}`,
                        outlineOffset: '-2px',
                      },
                    }}
                  >
                    <FolderOutlineIcon fontSize="small" />
                    <Typography
                      data-folder-name
                      noWrap
                      sx={{ color: 'text.primary', minWidth: 0, flex: 1 }}
                      variant="body2"
                    >
                      {item.name}
                    </Typography>
                  </ListItemButton>
                </TruncatedNameTooltip>
              </Stack>
              {isExpanded && (
                <FolderTreeItems
                  items={item.items ?? []}
                  cursor={nextCursor}
                  depth={depth + 1}
                  projectName={projectName}
                  rootFolder={rootFolder}
                  parentPath={path}
                  isPathExpanded={isPathExpanded}
                  toggleFolder={toggleFolder}
                  isMobile={isMobile}
                />
              )}
            </Box>
          );
        })}
    </Box>
  );
};

// The sidebar is intentionally scoped to the root folder specified in the URL.
// It provides navigation within that hierarchy, not across all project roots.

export const FolderTree = ({
  folder,
  projectName,
  targetPath,
  isPathExpanded,
  toggleFolder,
}: FolderTreeProps): ReactElement => {
  const theme = useTheme();
  const isMobile = useIsMobileSize();
  const cursor = targetPath ? [...(targetPath.path ?? [])] : [];
  const rootUrl = getFolderUrl(projectName, folder.metadata.name);
  const isRootSelected = cursor.length === 0;
  const rootName = getResourceDisplayName(folder);

  return (
    <Box component="ul" sx={{ width: '100%', minWidth: 0, listStyle: 'none', m: 0, p: 0 }}>
      <Box component="li">
        <Stack direction="row" alignItems="center" spacing={STACK_SPACING}>
          <Box sx={{ width: CHEVRON_SIZE, flexShrink: 0 }} />
          <TruncatedNameTooltip title={rootName} placement={isMobile ? 'bottom-start' : 'right'}>
            <ListItemButton
              component={Link}
              ref={isRootSelected && !isMobile ? scrollSelectedIntoView : undefined}
              to={rootUrl}
              selected={isRootSelected}
              aria-current={isRootSelected ? 'page' : undefined}
              sx={{
                flex: 1,
                minWidth: 0,
                minHeight: ITEM_BUTTON_MIN_HEIGHT,
                px: 0.5,
                py: 0.5,
                gap: 1,
                borderRadius: 1,
                '&.Mui-focusVisible': {
                  outline: (muiTheme) => `2px solid ${muiTheme.palette.primary.main}`,
                  outlineOffset: '-2px',
                },
              }}
            >
              <FolderOutlineIcon fontSize="small" />
              <Typography data-folder-name noWrap sx={{ color: 'text.primary', minWidth: 0, flex: 1 }} variant="body2">
                {rootName}
              </Typography>
            </ListItemButton>
          </TruncatedNameTooltip>
        </Stack>

        <FolderTreeItems
          items={folder.spec.items ?? []}
          cursor={cursor}
          depth={1}
          projectName={projectName}
          rootFolder={folder.metadata.name}
          parentPath={[]}
          isPathExpanded={isPathExpanded}
          toggleFolder={toggleFolder}
          isMobile={isMobile}
        />
      </Box>
    </Box>
  );
};

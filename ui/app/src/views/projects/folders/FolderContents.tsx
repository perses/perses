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

import { Link, List, ListItem, ListItemButton, Paper, Stack, Typography } from '@mui/material';
import type { FolderItem } from '@perses-dev/client';
import FolderOpenIcon from 'mdi-material-ui/FolderOpen';
import FolderOutlineIcon from 'mdi-material-ui/FolderOutline';
import DashboardOutlineIcon from 'mdi-material-ui/ViewDashboardOutline';
import { useMemo } from 'react';
import type { ReactElement } from 'react';
import { Link as RouterLink } from 'react-router-dom';

import { useSearchDashboards } from '../../../model/search-client';
import { useIsMobileSize } from '../../../utils/browser-size';
import { getDashboardUrl, getFolderUrl } from './folderPathUtil';
import { compareFolderItems } from './folderSortUtil';
import { TruncatedNameTooltip } from './TruncatedNameTooltip';

export interface FolderContentProps {
  items: FolderItem[];
  projectName: string;
  rootFolder: string;
  folderPath: readonly string[];
}

export const FolderContents = ({ items, folderPath, rootFolder, projectName }: FolderContentProps): ReactElement => {
  const { data: dashboards, isSuccess } = useSearchDashboards(projectName);

  const isMobile = useIsMobileSize();

  const dashboardNames = useMemo(
    () => new Map(dashboards?.map((dash) => [dash.metadata.name, dash.displayName])),
    [dashboards],
  );

  const visibleItems = useMemo(() => {
    return isSuccess ? items.filter((item) => item.kind === 'Folder' || dashboardNames.has(item.name)) : items;
  }, [items, isSuccess, dashboardNames]);

  const sortedItems = useMemo(
    () => visibleItems.toSorted((a, b) => compareFolderItems(a, b, dashboardNames)),
    [visibleItems, dashboardNames],
  );

  const seen = new Map<string, number>();

  return (
    <Paper
      variant="outlined"
      sx={{
        width: '100%',
        minWidth: 0,
        borderRadius: 2,
        overflow: 'hidden',
        bgcolor: 'background.paper',
      }}
    >
      {visibleItems.length === 0 ? (
        <Stack alignItems="center" justifyContent="center" spacing={1} py={8}>
          <FolderOpenIcon sx={{ fontSize: 48, color: 'text.disabled' }} />
          <Typography variant="subtitle1" component="h2" fontWeight={600}>
            This folder is empty
          </Typography>
          <Typography color="text.secondary">No folders or dashboards to display.</Typography>
          <Link component={RouterLink} to={`/projects/${encodeURIComponent(projectName)}/dashboards`}>
            Browse dashboards
          </Link>
        </Stack>
      ) : (
        <List disablePadding aria-label="Folder contents">
          {sortedItems.map((item) => {
            const url =
              item.kind === 'Folder'
                ? getFolderUrl(projectName, rootFolder, [...folderPath, item.name])
                : getDashboardUrl(projectName, item.name);

            const displayName = item.kind === 'Folder' ? item.name : dashboardNames.get(item.name) || item.name;

            const count = seen.get(url) ?? 0;
            seen.set(url, count + 1);
            const key = count === 0 ? url : `${url}#${count}`;

            return (
              <ListItem key={key} disablePadding>
                <TruncatedNameTooltip title={displayName} placement={isMobile ? 'bottom-start' : 'right'}>
                  <ListItemButton
                    component={RouterLink}
                    to={url}
                    sx={{
                      minWidth: 0,
                      minHeight: 44,
                      gap: 1,
                      color: 'text.primary',
                      '&.Mui-focusVisible': {
                        outline: (theme) => `2px solid ${theme.palette.primary.main}`,
                        outlineOffset: '-2px',
                      },
                    }}
                  >
                    {item.kind === 'Folder' ? (
                      <FolderOutlineIcon fontSize="small" sx={{ flexShrink: 0 }} />
                    ) : (
                      <DashboardOutlineIcon fontSize="small" sx={{ flexShrink: 0 }} />
                    )}
                    <Typography data-folder-name component="span" variant="body2" noWrap sx={{ minWidth: 0, flex: 1 }}>
                      {displayName}
                    </Typography>
                  </ListItemButton>
                </TruncatedNameTooltip>
              </ListItem>
            );
          })}
        </List>
      )}
    </Paper>
  );
};

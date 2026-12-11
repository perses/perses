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

import { Box, Link, Paper, Stack, Typography, useTheme } from '@mui/material';
import type { FolderItem } from '@perses-dev/client';
import { getTableCellLayout, Table } from '@perses-dev/components';
import type { TableColumnConfig } from '@perses-dev/components';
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

const createColumns = (
  projectName: string,
  rootFolder: string,
  folderPath: readonly string[],
  dashboardNames: ReadonlyMap<string, string>,
  isMobile: boolean,
): Array<TableColumnConfig<FolderItem>> => {
  return [
    {
      id: 'name',
      accessorKey: 'name',
      header: 'Name',
      align: 'left',
      width: 'auto',
      // Name tooltips are handled by TruncatedNameTooltip
      cellDescription: (): string => '',
      cell: ({ row }): ReactElement => {
        const item = row.original;
        const url =
          item.kind === 'Folder'
            ? getFolderUrl(projectName, rootFolder, [...folderPath, item.name])
            : getDashboardUrl(projectName, item.name);

        const displayName = item.kind === 'Folder' ? item.name : dashboardNames.get(item.name) || item.name;
        return (
          <TruncatedNameTooltip title={displayName} placement={isMobile ? 'bottom-start' : 'right'}>
            <Link
              component={RouterLink}
              to={url}
              variant="body2"
              underline="hover"
              sx={{
                width: '100%',
                py: 1,
                my: -1,
                display: 'inline-flex',
                alignItems: 'center',
                gap: 1,
                overflow: 'hidden',
                minWidth: 0,
                maxWidth: '100%',
                color: 'text.primary',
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
            </Link>
          </TruncatedNameTooltip>
        );
      },
    },
  ];
};

export const FolderContents = ({ items, folderPath, rootFolder, projectName }: FolderContentProps): ReactElement => {
  const { data: dashboards, isSuccess } = useSearchDashboards(projectName);
  const theme = useTheme();
  const isMobile = useIsMobileSize();
  const headerHeight = getTableCellLayout(theme, 'standard', {
    isHeader: true,
  }).height;

  const rowHeight = getTableCellLayout(theme, 'standard').height;

  // Each table cell has a 1px bottom border, check perses/shared repo
  const cellBorderWidth = 1;
  const tableHeight = headerHeight + cellBorderWidth + items.length * (rowHeight + cellBorderWidth);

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

  const columns = useMemo(
    () => createColumns(projectName, rootFolder, folderPath, dashboardNames, isMobile),
    [projectName, rootFolder, folderPath, dashboardNames, isMobile],
  );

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
        <Box
          sx={{
            width: '100%',
            minWidth: 0,
            // Prevent single-column table rows from collapsing on hover.
            // Remove this override once the upstream Table issue is resolved.
            // https://github.com/perses/perses/issues/4847
            '& .MuiTableCell-root:hover #original-cell': {
              position: 'relative',
              zIndex: 'auto',
              width: 'auto',
              minWidth: 0,
              overflow: 'hidden',
            },
          }}
        >
          <Table data={sortedItems} columns={columns} width="100%" height={tableHeight} />
        </Box>
      )}
    </Paper>
  );
};

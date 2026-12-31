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
import { useLayoutEffect, useMemo, useRef, useState } from 'react';
import type { ReactElement } from 'react';
import { Link as RouterLink } from 'react-router-dom';

import { useSearchDashboards } from '../../../model/search-client';
import { useIsMobileSize } from '../../../utils/browser-size';
import { getDashboardUrl, getFolderUrl } from './folderPathUtil';
import { compareFolderItems } from './folderSortUtil';
import { TruncatedNameTooltip } from './TruncatedNameTooltip';

const ROW_HEIGHT = 44;
const VIRTUALIZATION_THRESHOLD = 100;
const OVERSCAN = 10;
const INITIAL_WINDOW_SIZE = 30;

interface FolderContentRow {
  item: FolderItem;
  url: string;
  displayName: string;
  key: string;
}

interface VisibleRange {
  start: number;
  end: number;
}

function getVisibleRange(listEl: HTMLElement, totalCount: number): VisibleRange {
  if (totalCount === 0) {
    return { start: 0, end: 0 };
  }

  const rect = listEl.getBoundingClientRect();
  const rawStart = Math.floor(-rect.top / ROW_HEIGHT) - OVERSCAN;
  const rawEnd = Math.ceil((window.innerHeight - rect.top) / ROW_HEIGHT) + OVERSCAN;

  const start = Math.min(totalCount, Math.max(0, rawStart));
  const end = Math.max(start, Math.min(totalCount, rawEnd));

  return { start, end };
}

interface FolderContentsListProps {
  rows: FolderContentRow[];
  isMobile: boolean;
}

function FolderContentsList({ rows, isMobile }: FolderContentsListProps): ReactElement {
  const listRef = useRef<HTMLUListElement>(null);
  const pendingFocusEdgeRef = useRef<'first' | 'last' | undefined>(undefined);
  const totalCount = rows.length;
  const isVirtualized = totalCount >= VIRTUALIZATION_THRESHOLD;

  const [range, setRange] = useState<VisibleRange>(() => ({
    start: 0,
    end: INITIAL_WINDOW_SIZE,
  }));

  useLayoutEffect(() => {
    if (!isVirtualized) {
      return;
    }

    const listEl = listRef.current;
    if (!listEl) {
      return;
    }

    const updateRange = (): void => {
      const next = getVisibleRange(listEl, totalCount);
      setRange((prev) => (prev.start === next.start && prev.end === next.end ? prev : next));
    };

    let rafId: number | undefined;
    const scheduleUpdate = (): void => {
      if (rafId !== undefined) {
        return;
      }
      rafId = window.requestAnimationFrame(() => {
        rafId = undefined;
        updateRange();
      });
    };

    updateRange();

    window.addEventListener('scroll', scheduleUpdate, { passive: true });
    window.addEventListener('resize', scheduleUpdate, { passive: true });

    const resizeObserver =
      typeof ResizeObserver !== 'undefined' && document.body ? new ResizeObserver(scheduleUpdate) : undefined;
    resizeObserver?.observe(document.body);

    return (): void => {
      window.removeEventListener('scroll', scheduleUpdate);
      window.removeEventListener('resize', scheduleUpdate);
      resizeObserver?.disconnect();
      if (rafId !== undefined) {
        window.cancelAnimationFrame(rafId);
      }
    };
  }, [isVirtualized, totalCount]);

  const start = isVirtualized ? Math.min(totalCount, Math.max(0, range.start)) : 0;
  const end = isVirtualized ? Math.max(start, Math.min(totalCount, range.end)) : totalCount;
  const visibleRows = isVirtualized ? rows.slice(start, end) : rows;
  const visibleRowCount = visibleRows.length;
  const isEmptySlice = isVirtualized && visibleRowCount === 0;
  const paddingTop = isVirtualized ? start * ROW_HEIGHT : 0;
  const paddingBottom = isVirtualized ? (totalCount - end) * ROW_HEIGHT : 0;

  useLayoutEffect(() => {
    const edge = pendingFocusEdgeRef.current;
    if (!edge || visibleRowCount === 0) {
      return;
    }

    const listEl = listRef.current;
    if (!listEl) {
      return;
    }

    const links = listEl.querySelectorAll<HTMLElement>('a');
    const target = edge === 'first' ? links[0] : links[links.length - 1];
    if (!target) {
      return;
    }

    pendingFocusEdgeRef.current = undefined;
    target.focus();
    target.scrollIntoView?.({ block: 'nearest' });
  }, [visibleRowCount]);

  const handleEmptySliceFocus = (): void => {
    if (!isEmptySlice) {
      return;
    }

    if (start === 0 && end === 0) {
      pendingFocusEdgeRef.current = 'first';
      setRange({ start: 0, end: Math.min(totalCount, INITIAL_WINDOW_SIZE) });
    } else {
      pendingFocusEdgeRef.current = 'last';
      setRange({ start: Math.max(0, totalCount - INITIAL_WINDOW_SIZE), end: totalCount });
    }
  };

  return (
    <List
      ref={listRef}
      disablePadding
      aria-label="Folder contents"
      tabIndex={isEmptySlice ? 0 : undefined}
      onFocus={isEmptySlice ? handleEmptySliceFocus : undefined}
      style={isVirtualized ? { paddingTop, paddingBottom, overflowAnchor: 'none' } : undefined}
    >
      {visibleRows.map(({ item, url, displayName, key }, offset) => (
        <ListItem
          key={key}
          disablePadding
          aria-setsize={isVirtualized ? totalCount : undefined}
          aria-posinset={isVirtualized ? start + offset + 1 : undefined}
        >
          <TruncatedNameTooltip title={displayName} placement={isMobile ? 'bottom-start' : 'right'}>
            <ListItemButton
              component={RouterLink}
              to={url}
              sx={{
                minWidth: 0,
                minHeight: ROW_HEIGHT,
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
      ))}
    </List>
  );
}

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

  const rows = useMemo((): FolderContentRow[] => {
    const seen = new Map<string, number>();

    return sortedItems.map((item) => {
      const url =
        item.kind === 'Folder'
          ? getFolderUrl(projectName, rootFolder, [...folderPath, item.name])
          : getDashboardUrl(projectName, item.name);

      const displayName = item.kind === 'Folder' ? item.name : dashboardNames.get(item.name) || item.name;

      const count = seen.get(url) ?? 0;
      seen.set(url, count + 1);
      const key = count === 0 ? url : `${url}#${count}`;

      return { item, url, displayName, key };
    });
  }, [sortedItems, projectName, rootFolder, folderPath, dashboardNames]);

  const folderKey = `${projectName}\0${rootFolder}\0${folderPath.join('\0')}`;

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
        <FolderContentsList key={folderKey} rows={rows} isMobile={isMobile} />
      )}
    </Paper>
  );
};

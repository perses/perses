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

import { Box, Tooltip } from '@mui/material';
import type { GridColDef, GridFilterItem, GridFilterOperator } from '@mui/x-data-grid';
import { GridFilterInputValue } from '@mui/x-data-grid';
import type { GridInitialStateCommunity } from '@mui/x-data-grid/models/gridStateCommunity';
import type { DispatchWithPromise } from '@perses-dev/components';

import { formatAbsoluteTime, formatRelativeTime } from '../utils/dashboardTableUtils';
import type { DataGridStorageKey } from './datagrid';
import { TagChip } from './TagChip';

export const PROJECT_COL_DEF: GridColDef = {
  field: 'project',
  headerName: 'Project',
  type: 'string',
  flex: 2,
  minWidth: 150,
};

export const NAME_COL_DEF: GridColDef = {
  field: 'name',
  headerName: 'Name',
  type: 'string',
  flex: 3,
  minWidth: 150,
};

export const DISPLAY_NAME_COL_DEF: GridColDef = {
  field: 'displayName',
  headerName: 'Display Name',
  type: 'string',
  flex: 3,
  minWidth: 150,
};

export const VERSION_COL_DEF: GridColDef = {
  field: 'version',
  headerName: 'Version',
  type: 'number',
  align: 'right',
  headerAlign: 'right',
  flex: 1,
  minWidth: 80,
};

export const DESCRIPTION_COL_DEF: GridColDef = {
  field: 'description',
  headerName: 'Description',
  type: 'string',
  flex: 3,
  minWidth: 300,
};

export const CREATED_AT_COL_DEF: GridColDef = {
  field: 'createdAt',
  headerName: 'Creation Date',
  type: 'dateTime',
  flex: 1,
  minWidth: 125,
  valueGetter: (_, row) => new Date(row.createdAt),
  renderCell: (params) => (
    <Tooltip title={formatAbsoluteTime(params.value)} placement="top">
      <span>{formatRelativeTime(params.value)}</span>
    </Tooltip>
  ),
};

export const UPDATED_AT_COL_DEF: GridColDef = {
  field: 'updatedAt',
  headerName: 'Last Update',
  type: 'dateTime',
  flex: 1,
  minWidth: 125,
  valueGetter: (_, row) => new Date(row.updatedAt),
  renderCell: (params) => (
    <Tooltip title={formatAbsoluteTime(params.value)} placement="top">
      <span>{formatRelativeTime(params.value)}</span>
    </Tooltip>
  ),
};

export const VIEWED_AT_COL_DEF: GridColDef = {
  field: 'viewedAt',
  headerName: 'Last Seen',
  type: 'dateTime',
  flex: 1,
  minWidth: 125,
  valueGetter: (_, row) => (row.viewedAt ? new Date(row.viewedAt) : null),
  renderCell: (params) =>
    params.value ? (
      <Tooltip title={params.value.toUTCString()} placement="top">
        <span>{formatRelativeTime(params.value)}</span>
      </Tooltip>
    ) : (
      <span>—</span>
    ),
};

// MUI DataGrid does not provide built-in filter operators for array column types,
// so we define custom operators for the tags field.
const tagsFilterOperators: Array<GridFilterOperator<{ tags?: string[] }, string[]>> = [
  {
    label: 'contains',
    value: 'contains',
    getApplyFilterFn: (filterItem: GridFilterItem): ((value: string[]) => boolean) | null => {
      if (!filterItem.value) {
        return null;
      }
      const searchValue = filterItem.value.toLowerCase();
      return (value): boolean => {
        return value?.some((tag) => tag.toLowerCase().includes(searchValue)) ?? false;
      };
    },
    InputComponent: GridFilterInputValue,
  },
  {
    label: 'equals',
    value: 'equals',
    getApplyFilterFn: (filterItem: GridFilterItem): ((value: string[]) => boolean) | null => {
      if (!filterItem.value) {
        return null;
      }
      const searchValue = filterItem.value.toLowerCase();
      return (value): boolean => {
        return value?.some((tag) => tag.toLowerCase() === searchValue) ?? false;
      };
    },
    InputComponent: GridFilterInputValue,
  },
  {
    label: 'is empty',
    value: 'isEmpty',
    getApplyFilterFn: (): ((value: string[]) => boolean) => {
      return (value): boolean => {
        return !value || value.length === 0;
      };
    },
    requiresFilterValue: false,
  },
  {
    label: 'is not empty',
    value: 'isNotEmpty',
    getApplyFilterFn: (): ((value: string[]) => boolean) => {
      return (value): boolean => {
        return value !== undefined && value.length > 0;
      };
    },
    requiresFilterValue: false,
  },
];

export const TAGS_COL_DEF: GridColDef = {
  field: 'tags',
  headerName: 'Tags',
  flex: 2,
  minWidth: 150,
  sortable: false,
  filterOperators: tagsFilterOperators,
  getApplyQuickFilterFn: (value: string) => {
    if (!value) {
      return null;
    }
    const searchValue = value.toLowerCase();
    return (cellValue): boolean => {
      const tags = cellValue as string[] | undefined;
      return tags?.some((tag) => tag.toLowerCase().includes(searchValue)) ?? false;
    };
  },
  renderCell: (params) => (
    <Box sx={{ display: 'flex', gap: 0.5, flexWrap: 'wrap', alignItems: 'center', height: '100%' }}>
      {(params.value ?? []).map((tag: string) => (
        <TagChip key={tag} label={tag} />
      ))}
    </Box>
  ),
};

export interface ListProperties {
  hideToolbar?: boolean;
  initialState?: GridInitialStateCommunity;
  // Identifies the list to save its settings in the local storage, see usePersistedDataGridState.
  storageKey?: DataGridStorageKey;
  isLoading?: boolean;
}

export interface ListPropertiesWithCallbacks<T> extends ListProperties {
  data: T[];
  onCreate: DispatchWithPromise<T>;
  onUpdate: DispatchWithPromise<T>;
  onDelete: DispatchWithPromise<T>;
}

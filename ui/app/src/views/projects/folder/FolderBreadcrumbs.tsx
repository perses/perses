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

import type { FolderItem } from '@perses-dev/client';
import { getResourceDisplayName } from '@perses-dev/components';
import ArchiveIcon from 'mdi-material-ui/Archive';
import FolderOutlinedIcon from 'mdi-material-ui/FolderOutline';
import type { ReactElement } from 'react';

import {
  Breadcrumbs,
  HomeLinkCrumb,
  LinkCrumb,
  StackCrumb,
  TitleCrumb,
} from '../../../components/breadcrumbs/breadcrumbs';
import { useProject } from '../../../model/project-client';
import { getFolderUrl } from './folderPathUtil';

interface FolderBreadcrumbsProps {
  projectName: string;
  rootFolder: string;
  rootDisplayName: string;
  path: readonly FolderItem[];
}

export const FolderBreadcrumbs = (props: FolderBreadcrumbsProps): ReactElement => {
  const { projectName, path, rootDisplayName, rootFolder } = props;
  const { data: project } = useProject(projectName);

  const projectDisplayName = project ? getResourceDisplayName(project) : projectName;

  const rootUrl = getFolderUrl(projectName, rootFolder);
  return (
    <Breadcrumbs id="breadcrumbs" itemsBeforeCollapse={3} itemsAfterCollapse={2}>
      <HomeLinkCrumb />
      <LinkCrumb to={`/projects/${encodeURIComponent(projectName)}`}>
        <StackCrumb>
          <ArchiveIcon />
          <TitleCrumb inheritTypography={true}>{projectDisplayName}</TitleCrumb>
        </StackCrumb>
      </LinkCrumb>
      {!path.length ? (
        <StackCrumb>
          <FolderOutlinedIcon />
          <TitleCrumb>{rootDisplayName}</TitleCrumb>
        </StackCrumb>
      ) : (
        <LinkCrumb to={rootUrl}>{rootDisplayName}</LinkCrumb>
      )}

      {path.map((item, index) => {
        const segments = path.slice(0, index + 1).map((folder) => folder.name);
        const url = getFolderUrl(projectName, rootFolder, segments);
        const isCurrent = index === path.length - 1;
        return isCurrent ? (
          <StackCrumb key={url}>
            <FolderOutlinedIcon />
            <TitleCrumb>{item.name}</TitleCrumb>
          </StackCrumb>
        ) : (
          <LinkCrumb key={url} to={url}>
            {item.name}
          </LinkCrumb>
        );
      })}
    </Breadcrumbs>
  );
};

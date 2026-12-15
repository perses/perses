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

import type { ChipProps } from '@mui/material';
import { Chip } from '@mui/material';
import { chipClasses } from '@mui/material/Chip';
import { useTheme } from '@mui/material/styles';
import type { ReactElement } from 'react';

import { tagColor } from '../utils/tagColor';

type TagChipProps = Omit<ChipProps, 'label'> & { label: string };

export function TagChip({ label, sx, ...rest }: TagChipProps): ReactElement {
  const theme = useTheme();
  const background = tagColor(label);
  const text = theme.palette.getContrastText(background);
  return (
    <Chip
      label={label}
      size="small"
      {...rest}
      sx={[
        {
          backgroundColor: background,
          color: text,
          [`& .${chipClasses.deleteIcon}`]: {
            color: text,
            '&:hover, &:active': { color: text },
          },
          [`&.${chipClasses.focusVisible}`]: {
            backgroundColor: background,
            outline: `2px solid ${theme.palette.text.primary}`,
            outlineOffset: 2,
          },
        },
        ...(Array.isArray(sx) ? sx : [sx ?? false]),
      ]}
    />
  );
}

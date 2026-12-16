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

import { Tooltip } from '@mui/material';
import type { TooltipProps } from '@mui/material';
import { useRef, useState } from 'react';
import type { ReactElement } from 'react';

interface TruncatedNameTooltipProps {
  title: string;
  placement: TooltipProps['placement'];
  children: ReactElement;
}

export const TruncatedNameTooltip = ({ title, placement, children }: TruncatedNameTooltipProps): ReactElement => {
  const ref = useRef<HTMLElement>(null);
  const [open, setOpen] = useState(false);

  const handleOpen = (): void => {
    const label = ref.current?.querySelector<HTMLElement>('[data-folder-name]');
    setOpen(!!label && label.scrollWidth > label.clientWidth);
  };
  return (
    <Tooltip
      ref={ref}
      title={title}
      placement={placement}
      open={open}
      onOpen={handleOpen}
      onClose={() => {
        setOpen(false);
      }}
      arrow
    >
      {children}
    </Tooltip>
  );
};

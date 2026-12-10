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

import { tagColors } from './tagColor';

describe('tagColors', () => {
  it('keeps one color for a name, whatever the case', () => {
    expect(tagColors('Fleet')).toEqual(tagColors('fleet'));
    expect(tagColors('fleet')).toEqual(tagColors('FLEET'));
  });

  it('keeps a stable color for a known name', () => {
    expect(tagColors('catalog').background).toBe('#4C7A3F');
    expect(tagColors('fleet').background).toBe('#0A437C');
    expect(tagColors('team').background).toBe('#7662B1');
  });

  it('gives a different color to a different name', () => {
    expect(tagColors('fleet').background).not.toBe(tagColors('catalog').background);
  });
});

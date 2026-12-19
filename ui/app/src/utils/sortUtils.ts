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

const naturalCollator = new Intl.Collator(undefined, { numeric: true });

/**
 * Compares two strings using natural numeric ordering (e.g. "Team 2" before "Team 10").
 */
export function compareNaturally(a: string, b: string): number {
  return naturalCollator.compare(a, b);
}

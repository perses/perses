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

/**
 * The shared CSS entry points ship no type declarations, so TypeScript needs these
 * stubs to accept the side-effect imports; rspack handles the actual CSS.
 */
declare module '@perses-dev/design-tokens/css';
declare module '@perses-dev/components/next/css';

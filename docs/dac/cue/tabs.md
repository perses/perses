# Tabs builder

The Tabs builder helps creating a dashboard organized in tabs, each tab holding its own panel groups. Its output is
passed to the `#tabs` parameter of the [Dashboard builder](./dashboard.md).

## Usage

```cue
package myDaC

import (
    tabsBuilder "github.com/perses/perses/cue/dac-utils/tabs"
)

tabsBuilder & {} // input parameters expected
```

## Parameters

| Parameter     | Type     | Mandatory/Optional | Description                                                                                                          |
| ------------- | -------- | ------------------ | -------------------------------------------------------------------------------------------------------------------- |
| `#input`      | [...tab] | Mandatory          | Each array element provides the information to build a tab.                                                          |
| `#defaultTab` | string   | Optional           | The name of the tab displayed by default, which must match the `#name` of a tab. The first tab is used when not set. |

### tab parameters

| Parameter      | Type                                                    | Mandatory/Optional | Description                                                                                                                             |
| -------------- | ------------------------------------------------------- | ------------------ | --------------------------------------------------------------------------------------------------------------------------------------- |
| `#name`        | string                                                  | Mandatory          | The identifier of the tab, used in the URL of the dashboard. It must be unique and follow the Perses naming rules.                      |
| `#display`     | [Display](../../api/dashboard.md#display-specification) | Optional           | The label (and description) of the tab. The name is displayed when not set.                                                             |
| `#panelGroups` | [...panelGroupBuilder]                                  | Optional           | The panel groups of the tab, built with the `panelgroup` builder (see [Panel Groups](./panelgroups.md)). The tab is empty when not set. |

The panels get the keys `<tab index>_<panel group index>_<panel index>`.

## Example

```cue
package myDaC

import (
    dashboardBuilder "github.com/perses/perses/cue/dac-utils/dashboard"
    panelGroupBuilder "github.com/perses/perses/cue/dac-utils/panelgroup"
    tabsBuilder "github.com/perses/perses/cue/dac-utils/tabs"
)

#cpuPanel: {} // v1.#Panel object
#diskPanel: {} // v1.#Panel object

dashboardBuilder & {
    #name: "ContainersMonitoring"
    #project: "MyProject"
    #tabs: tabsBuilder & {
        #defaultTab: "details"
        #input: [
            {
                #name: "overview"
                #display: name: "Overview"
                #panelGroups: [
                    panelGroupBuilder & {#title: "CPU", #cols: 2, #panels: [#cpuPanel]},
                ]
            },
            {
                #name: "details"
                #panelGroups: [
                    panelGroupBuilder & {#title: "Disk", #cols: 1, #panels: [#diskPanel]},
                ]
            },
        ]
    }
}
```

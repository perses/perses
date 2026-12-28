# Tab Builder

The tab builder helps creating the tabs of a dashboard organized in tabs. Each tab holds its own panel groups.

## Constructor

```golang
import "github.com/perses/perses/go-sdk/dashboard"
import "github.com/perses/perses/go-sdk/tab"

var options []tab.Option
dashboard.AddTab("overview", options...)
```

Need to provide the name of the tab and a list of options. The name is the identifier of the tab, used in the URL of
the dashboard: it must be a valid Perses name, unique within the dashboard.

## Default options

None.

## Available options

### DisplayName

```golang
import "github.com/perses/perses/go-sdk/tab"

tab.DisplayName("Overview")
```

Define the label of the tab displayed in the tab bar. The name of the tab is displayed when not set.

### Description

```golang
import "github.com/perses/perses/go-sdk/tab"

tab.Description("The main metrics")
```

Define the description of the tab.

### AddPanelGroup

```golang
import "github.com/perses/perses/go-sdk/tab"
import "github.com/perses/perses/go-sdk/panel-group"

var panelGroupOptions []panelgroup.Option
tab.AddPanelGroup("My Super Panel Group", panelGroupOptions...)
```

Add a panel group to the tab. More info at [Panel Group](./panel-group.md).

### AddCustomPanelGroup

```golang
import "github.com/perses/perses/go-sdk/tab"
import "github.com/perses/perses/go-sdk/panel-group"

var panelGroupOptions []panelgroup.Option
tab.AddCustomPanelGroup("My Super Panel Group", []tab.GridItem{{X: 0, Y: 0, W: 24, H: 6}}, panelGroupOptions...)
```

Add a panel group to the tab, with the position and size of each panel. There must be one position per panel.

## Example

```golang
package main

import (
	"github.com/perses/perses/go-sdk/dashboard"
	panelgroup "github.com/perses/perses/go-sdk/panel-group"
	"github.com/perses/perses/go-sdk/tab"
)

func main() {
	dashboard.New("ExampleDashboard",
		dashboard.ProjectName("MyProject"),
		dashboard.AddTab("overview",
			tab.DisplayName("Overview"),
			tab.AddPanelGroup("CPU", panelgroup.PanelsPerLine(2)),
		),
		dashboard.AddTab("details",
			tab.AddPanelGroup("Disk"),
		),
		dashboard.DefaultTab("details"),
	)
}
```

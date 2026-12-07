# Dashboard Builder

## Constructor

```golang
import "github.com/perses/perses/go-sdk/dashboard"

var options []dashboard.Option
dashboard.New("my Super Dashboard", options...)
```

Need to provide the name of the dashboard and a list of options.

## Default options

- [Name()](#name): with the name provided in the constructor
- [Duration()](#duration): one hour

## Available options

### Name

```golang
import "github.com/perses/perses/go-sdk/dashboard" 

dashboard.Name("My Super Dashboard")
```

Define the dashboard metadata name and display name.

### ProjectName

```golang
import "github.com/perses/perses/go-sdk/dashboard" 

dashboard.ProjectName("MySuperProject")
```

Define the dashboard project name in metadata.

### Duration

```golang
import "time"
import "github.com/perses/perses/go-sdk/dashboard" 

dashboard.Duration(2*time.Hour)
```

Define the dashboard duration.

### RefreshInterval

```golang
import "time"
import "github.com/perses/perses/go-sdk/dashboard" 

dashboard.RefreshInterval(15*time.Minute)
```

Define the dashboard refresh interval.

### AddPanelGroup

```golang
import "github.com/perses/perses/go-sdk/dashboard"
import "github.com/perses/perses/go-sdk/panel-group"

var panelGroupOptions []panelgroup.Option
dashboard.AddPanelGroup("My Super Panel Group", panelGroupOptions...)
```

Add a panel group to the dashboard. More info at [Panel Group](./panel-group.md).

### AddTab

```golang
import "github.com/perses/perses/go-sdk/dashboard"
import "github.com/perses/perses/go-sdk/tab"

var tabOptions []tab.Option
dashboard.AddTab("overview", tabOptions...)
```

Add a tab to the dashboard, which then organizes its panel groups in tabs: the panel groups are added inside the tabs,
so `AddTab` can't be combined with `AddPanelGroup` or `AddCustomPanelGroup`. The name is the identifier of the tab, used
in URLs: it must be a valid Perses name, unique within the dashboard. More info at [Tab](./tab.md).

### DefaultTab

```golang
import "github.com/perses/perses/go-sdk/dashboard"

dashboard.DefaultTab("overview")
```

Define the tab displayed by default, by name. Without it, the first tab is displayed by default.

### AddDatasource

```golang
import "github.com/perses/perses/go-sdk/dashboard"
import "github.com/perses/perses/go-sdk/datasource"

var datasourceOptions []datasource.Option
dashboard.AddDatasource("MySuperDatasourceName", datasourceOptions...)
```

Add a local datasource to the dashboard. More info at [Datasource](./datasource.md).

### AddAnnotation

```golang
import "github.com/perses/perses/go-sdk/dashboard"
import "github.com/perses/perses/go-sdk/annotation"

dashboard.AddAnnotation("Deployments", annotationPlugin(), annotation.Color("#ff0000"))
```

Add an annotation to the dashboard. More info at [Annotation](./annotation.md).

### AddVariable

```golang
import "github.com/perses/perses/go-sdk/dashboard"
import "github.com/perses/perses/go-sdk/variable"

var variableOptions []variable.Option
dashboard.AddVariable("MySuperVariableName", variableOptions...)
```

Add a local variable to the dashboard. More info at [Variable](./variable.md).

### AddVariableGroup

```golang
import "github.com/perses/perses/go-sdk/dashboard" 
import "github.com/perses/perses/go-sdk/variable-group"

var variableGroupOptions []variablegroup.Option
dashboard.AddVariableGroup(variableGroupOptions...)
```

Add a group of variables to the dashboard. More info at [Variable Group](./variable-group.md).

## Example

```golang
package main

import (
	"time"

	"github.com/perses/perses/go-sdk/dashboard"
	panelgroup "github.com/perses/perses/go-sdk/panel-group"
	listVar "github.com/perses/perses/go-sdk/variable/list-variable"
	"github.com/perses/plugins/markdown/sdk/go"
	promDs "github.com/perses/plugins/prometheus/sdk/go/datasource"
	labelValuesVar "github.com/perses/plugins/prometheus/sdk/go/variable/label-values"
)

func main() {
	dashboard.New("Example Dashboard",
		dashboard.ProjectName("MyProject"),
		dashboard.RefreshInterval(1*time.Minute),
		dashboard.Duration(24*time.Hour),

		// VARIABLES
		dashboard.AddVariable("stack",
			listVar.List(
				labelValuesVar.PrometheusLabelValues("stack",
					labelValuesVar.Matchers("thanos_build_info{}"),
					labelValuesVar.Datasource("promDemo"),
				),
				listVar.DisplayName("PaaS"),
			),
		),

		// ROWS
		dashboard.AddPanelGroup("Info",
			panelgroup.PanelsPerLine(3),

			// PANELS
			panelgroup.AddPanel("Contact",
				markdown.Markdown("Dashboard owner: [John Doe](mailto:zzz)"),
			),
		),

		// DATASOURCES
		dashboard.AddDatasource("promDemo", promDs.Prometheus(promDs.HTTPProxy("#####"))),
	)
}

```

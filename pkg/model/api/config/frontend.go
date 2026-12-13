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

package config

import (
	"encoding/json"
	"fmt"
	"net/url"
	"slices"
	"strings"
	"time"
	_ "time/tzdata"

	"github.com/perses/spec/go/common"
	"github.com/sirupsen/logrus"
)

var defaultTimeRangeOptions = []common.DurationString{
	"5m",
	"15m",
	"30m",
	"1h",
	"6h",
	"12h",
	"24h",
	"7d",
	"14d",
}

var defaultAutoRefreshOptions = []common.DurationString{
	"0s",
	"5s",
	"10s",
	"15s",
	"30s",
	"60s",
}

type FrontendTheme string

const defaultRowsPerPage uint8 = 25

var allowedRowsPerPage = []uint8{10, 25, 50, 100}

const (
	DarkTheme  FrontendTheme = "dark"
	LightTheme FrontendTheme = "light"
)

type Explorer struct {
	Enable bool `json:"enable" yaml:"enable"`
}

// Experimental contains the frontend features that are not stable yet. Behavior and config may change in the future.
type Experimental struct {
	// EnableNextComponents makes the UI render the `next` (Base UI) components instead of the MUI ones.
	// Defaults to false (MUI components) when omitted.
	EnableNextComponents bool `json:"enable_next_components,omitempty" yaml:"enable_next_components,omitempty"`
}

type Banner struct {
	Severity string `json:"severity" yaml:"severity"`
	Message  string `json:"message" yaml:"message"`
}

func (b *Banner) Verify() error {
	allowedSeverities := []string{"error", "warning", "info"}
	if len(b.Severity) == 0 {
		b.Severity = "info"
	}
	if !slices.Contains(allowedSeverities, b.Severity) {
		return fmt.Errorf("invalid banner severity value '%s'. Must be one of: error, warning, info", b.Severity)
	}
	if len(b.Message) == 0 {
		return fmt.Errorf("frontend.banner.message is required when banner is filled")
	}
	return nil
}

// Logo contains the images displayed in place of the Perses logo.
type Logo struct {
	// NavbarURL is the URL of the image displayed in the navigation bar.
	NavbarURL string `json:"navbar_url,omitempty" yaml:"navbar_url,omitempty"`
	// SignInURL is the URL of the image displayed on the sign-in, sign-up and authentication error pages.
	SignInURL string `json:"sign_in_url,omitempty" yaml:"sign_in_url,omitempty"`
}

func (l *Logo) Verify() error {
	if err := validateLogoURL(l.NavbarURL); err != nil {
		return fmt.Errorf("invalid frontend.logo.navbar_url: %w", err)
	}
	if err := validateLogoURL(l.SignInURL); err != nil {
		return fmt.Errorf("invalid frontend.logo.sign_in_url: %w", err)
	}
	return nil
}

// validateLogoURL accepts an http(s) URL, a data URL or an absolute path. A relative path is rejected, as it would be
// resolved against the URL of the current page and the image would only be found on some pages.
// An empty URL is accepted as well, the Perses logo is then kept.
func validateLogoURL(rawURL string) error {
	if len(rawURL) == 0 {
		return nil
	}
	u, err := url.Parse(rawURL)
	if err != nil {
		return err
	}
	switch u.Scheme {
	case "http", "https", "data":
		return nil
	case "":
		if !strings.HasPrefix(rawURL, "/") {
			return fmt.Errorf("%q is a relative path, it must start with '/'", rawURL)
		}
		return nil
	default:
		return fmt.Errorf("unsupported scheme %q, it must be one of: http, https, data", u.Scheme)
	}
}

type TimeRange struct {
	DisableCustomTimeRange bool                    `json:"disable_custom,omitempty" yaml:"disable_custom,omitempty"`
	DisableZoomTimeRange   bool                    `json:"disable_zoom,omitempty" yaml:"disable_zoom,omitempty"`
	Options                []common.DurationString `json:"options,omitempty" yaml:"options,omitempty"`
}

type AutoRefresh struct {
	Disable bool                    `json:"disable,omitempty" yaml:"disable,omitempty"`
	Options []common.DurationString `json:"options,omitempty" yaml:"options,omitempty"`
}

func (p *AutoRefresh) Verify() error {
	if len(p.Options) == 0 {
		p.Options = defaultAutoRefreshOptions
	}
	return nil
}

// DefaultUserPreferences contains the preferences used when the user has not
// stored an explicit preference in their browser.
type DefaultUserPreferences struct {
	Timezone    string        `json:"timezone,omitempty" yaml:"timezone,omitempty"`
	RowsPerPage uint8         `json:"rows_per_page,omitempty" yaml:"rows_per_page,omitempty"`
	Theme       FrontendTheme `json:"theme,omitempty" yaml:"theme,omitempty"`
}

func (p *DefaultUserPreferences) Verify() error {
	if len(p.Timezone) > 0 && p.Timezone != "local" {
		if _, err := time.LoadLocation(p.Timezone); err != nil {
			return fmt.Errorf("invalid frontend.default_user_preferences.timezone %q: %w", p.Timezone, err)
		}
	}
	if p.RowsPerPage == 0 {
		p.RowsPerPage = defaultRowsPerPage
	}
	if !slices.Contains(allowedRowsPerPage, p.RowsPerPage) {
		return fmt.Errorf("frontend.default_user_preferences.rows_per_page must be one of: 10, 25, 50, 100")
	}
	if len(p.Theme) == 0 {
		p.Theme = LightTheme
	}
	if p.Theme != LightTheme && p.Theme != DarkTheme {
		return fmt.Errorf("frontend.default_user_preferences.theme must be one of: light, dark")
	}
	return nil
}

func (t *TimeRange) Verify() error {
	if len(t.Options) == 0 {
		t.Options = defaultTimeRangeOptions
	}
	sortedOptions, err := sortTimeRangeOptions(t.Options)
	if err != nil {
		return err
	}
	t.Options = sortedOptions
	return nil
}

// sortTimeRangeOptions returns the given duration options sorted in ascending order,
// so that the time range dropdown in the UI is always displayed from shortest to longest.
func sortTimeRangeOptions(options []common.DurationString) ([]common.DurationString, error) {
	type parsedOption struct {
		raw      common.DurationString
		duration common.Duration
	}
	parsedOptions := make([]parsedOption, 0, len(options))
	for _, opt := range options {
		duration, err := common.ParseDuration(string(opt))
		if err != nil {
			return nil, fmt.Errorf("invalid frontend.time_range.options value '%s': %w", opt, err)
		}
		parsedOptions = append(parsedOptions, parsedOption{raw: opt, duration: duration})
	}
	slices.SortStableFunc(parsedOptions, func(a, b parsedOption) int {
		switch {
		case a.duration < b.duration:
			return -1
		case a.duration > b.duration:
			return 1
		default:
			return 0
		}
	})
	sorted := make([]common.DurationString, len(parsedOptions))
	for i, opt := range parsedOptions {
		sorted[i] = opt.raw
	}
	return sorted, nil
}

type DashboardSelector struct {
	// Project is the name of the project (dashboard.metadata.project)
	Project string `json:"project" yaml:"project"`
	// Dashboard is the name of the dashboard (dashboard.metadata.name).
	// When omitted, all dashboards from the project are considered important.
	Dashboard string `json:"dashboard,omitempty" yaml:"dashboard,omitempty"`
}

type ImportantDashboardGroup struct {
	Title       string              `json:"title,omitempty" yaml:"title,omitempty"`
	Description string              `json:"description,omitempty" yaml:"description,omitempty"`
	Dashboards  []DashboardSelector `json:"dashboards,omitempty" yaml:"dashboards,omitempty"`
}

// ImportantDashboards also accepts the deprecated flat list of DashboardSelector, converted into a single untitled group.
type ImportantDashboards []ImportantDashboardGroup

func (d *ImportantDashboards) UnmarshalJSON(data []byte) error {
	var raw []map[string]json.RawMessage
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}
	isLegacy, err := isLegacyImportantDashboardsFormat(raw)
	if err != nil {
		return err
	}
	if !isLegacy {
		return json.Unmarshal(data, (*[]ImportantDashboardGroup)(d))
	}
	var selectors []DashboardSelector
	if err := json.Unmarshal(data, &selectors); err != nil {
		return err
	}
	*d = ImportantDashboards{{Dashboards: selectors}}
	return nil
}

func (d *ImportantDashboards) UnmarshalYAML(unmarshal func(any) error) error {
	var raw []map[string]any
	if err := unmarshal(&raw); err != nil {
		return err
	}
	isLegacy, err := isLegacyImportantDashboardsFormat(raw)
	if err != nil {
		return err
	}
	if !isLegacy {
		return unmarshal((*[]ImportantDashboardGroup)(d))
	}
	var selectors []DashboardSelector
	if err := unmarshal(&selectors); err != nil {
		return err
	}
	*d = ImportantDashboards{{Dashboards: selectors}}
	warnLegacyImportantDashboardsFormat()
	return nil
}

func (d *ImportantDashboards) Verify() error {
	for i, group := range *d {
		if len(group.Dashboards) == 0 {
			return fmt.Errorf("frontend.important_dashboards[%d]: at least one entry is required in 'dashboards'", i)
		}
		for j, selector := range group.Dashboards {
			if len(selector.Project) == 0 {
				return fmt.Errorf("frontend.important_dashboards[%d].dashboards[%d]: 'project' is required", i, j)
			}
		}
	}
	return nil
}

func isLegacyImportantDashboardsFormat[T any](items []map[string]T) (bool, error) {
	hasLegacyItem := false
	hasGroupedItem := false
	for _, item := range items {
		for key := range item {
			switch key {
			case "project", "dashboard":
				hasLegacyItem = true
			case "title", "description", "dashboards":
				hasGroupedItem = true
			}
		}
	}
	if hasLegacyItem && hasGroupedItem {
		return false, fmt.Errorf("frontend.important_dashboards: cannot mix the legacy selector format and the grouped format")
	}
	return hasLegacyItem, nil
}

func warnLegacyImportantDashboardsFormat() {
	logrus.Warn("'frontend.important_dashboards' flat selector format is deprecated and will be removed in v0.57.0. Please group entries under 'frontend.important_dashboards[].dashboards' instead")
}

type Frontend struct {
	// When it is true, Perses won't serve the frontend anymore, and any other config set here will be ignored
	Disable bool `json:"disable" yaml:"disable"`
	// EnableKeyboardShortcuts enables keyboard shortcuts in the UI. Defaults to true when omitted.
	EnableKeyboardShortcuts *bool `json:"enable_keyboard_shortcuts,omitempty" yaml:"enable_keyboard_shortcuts,omitempty"`
	// EnablePluginVersioning enables the dashboard "lock" button that pins every plugin to its latest available
	// version. Defaults to false (feature hidden) when omitted.
	EnableLockMode bool `json:"enable_lock_mode,omitempty" yaml:"enable_lock_mode,omitempty"`
	// Experimental contains the frontend features that are not stable yet.
	Experimental *Experimental `json:"experimental,omitempty" yaml:"experimental,omitempty"`
	// Explorer is activating the different kind of explorer supported.
	// Be sure you have installed an associated plugin for each explorer type.
	Explorer Explorer `json:"explorer" yaml:"explorer"`
	// Logo contains the images displayed in place of the Perses logo
	Logo *Logo `json:"logo,omitempty" yaml:"logo,omitempty"`
	// Information contains Markdown content to be display on the home page
	Information string `json:"information,omitempty" yaml:"information,omitempty"`
	// ImportantDashboards contains grouped important dashboard selectors.
	// Each selector can target one dashboard or an entire project when dashboard is omitted.
	ImportantDashboards ImportantDashboards `json:"important_dashboards,omitempty" yaml:"important_dashboards,omitempty"`
	// TimeRange contains the time range configuration for the dropdown
	TimeRange *TimeRange `json:"time_range,omitempty" yaml:"time_range,omitempty"`
	// AutoRefresh contains the auto-refresh configuration for dashboards
	AutoRefresh AutoRefresh `json:"auto_refresh,omitempty" yaml:"auto_refresh,omitempty"`
	// BannerInfo contains the content to be display in a banner at the top of each page along with the severity of the information
	Banner *Banner `json:"banner,omitempty" yaml:"banner,omitempty"`
	// DefaultUserPreferences contains server-wide defaults for user preferences.
	DefaultUserPreferences *DefaultUserPreferences `json:"default_user_preferences,omitempty" yaml:"default_user_preferences,omitempty"`
}

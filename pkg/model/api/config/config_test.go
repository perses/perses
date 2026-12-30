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
	"encoding/hex"
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"github.com/perses/common/config"
	"github.com/perses/perses/pkg/model/api/v1/role"
	"github.com/perses/perses/pkg/model/api/v1/secret"
	"github.com/perses/spec/go/common"
	"github.com/stretchr/testify/assert"
)

func defaultConfig() Config {
	cfg, _ := Resolve("")
	return cfg
}

func TestJSONMarshalConfig(t *testing.T) {
	testSuite := []struct {
		title string
		cfg   Config
		jason string
	}{
		{
			title: "empty config",
			cfg:   Config{},
			jason: `{
  "security": {
    "readonly": false,
    "cookie": {
      "secure": false
    },
    "enable_auth": false,
    "authorization": {},
    "authentication": {
      "disable_sign_up": false,
      "providers": {
        "enable_native": false
      }
    },
    "cors": {
      "enable": false
    },
    "content_security_policy": {
      "disable": false
    }
  },
  "database": {},
  "dashboard": {},
  "provisioning": {},
  "datasource": {
    "global": {
      "disable": false
    },
    "project": {
      "disable": false
    },
    "disable_local": false,
    "proxy": {
      "deny_private_networks": false
    }
  },
  "variable": {
    "global": {
      "disable": false
    },
    "project": {
      "disable": false
    },
    "disable_local": false
  },
  "ephemeral_dashboard": {
    "enable": false,
    "cleanup_interval": "0s"
  },
  "frontend": {
    "disable": false,
    "explorer": {
      "enable": false
    },
    "auto_refresh": {}
  },
  "plugin": {
    "enable_dev": false
  },
  "search": {
    "index_keys": {}
  },
  "opentelemetry": {}
}`,
		},
		{
			title: "default config",
			cfg:   defaultConfig(),
			jason: `{
  "security": {
    "readonly": false,
    "cookie": {
      "same_site": "lax",
      "secure": false
    },
    "encryption_key": "\u003csecret\u003e",
    "enable_auth": false,
    "authorization": {},
    "authentication": {
      "access_token_ttl": "15m",
      "refresh_token_ttl": "1d",
      "disable_sign_up": false,
      "providers": {
        "enable_native": false
      }
    },
    "cors": {
      "enable": false
    },
    "content_security_policy": {
      "disable": false,
      "policy": "script-src 'self' 'unsafe-eval'; object-src 'none'; base-uri 'self'"
    }
  },
  "database": {
    "file": {
      "folder": "./local_db",
      "extension": "yaml",
      "case_sensitive": false
    }
  },
  "dashboard": {},
  "provisioning": {
    "interval": "1h"
  },
  "datasource": {
    "global": {
      "disable": false
    },
    "project": {
      "disable": false
    },
    "disable_local": false,
    "proxy": {
      "deny_private_networks": false,
      "http": {
        "max_idle_conns": 100,
        "max_idle_conns_per_host": 10,
        "default_timeout": "30s",
        "max_timeout": "30s",
        "sigv4": {
          "allow_default_credentials": false,
          "max_body_bytes": 4194304
        }
      }
    }
  },
  "variable": {
    "global": {
      "disable": false
    },
    "project": {
      "disable": false
    },
    "disable_local": false
  },
  "ephemeral_dashboard": {
    "enable": false,
    "cleanup_interval": "0s"
  },
  "frontend": {
    "disable": false,
    "explorer": {
      "enable": false
    },
    "auto_refresh": {
      "options": [
        "0s",
        "5s",
        "10s",
        "15s",
        "30s",
        "60s"
      ]
    }
  },
  "plugin": {
    "path": "plugins",
    "archive_paths": [
      "plugins-archive"
    ],
    "enable_dev": false
  },
  "search": {
    "check_latest_update_interval": "30s",
    "index_keys": {
      "dashboard": [
        "metadata.name",
        "spec.display.name"
      ]
    }
  },
  "opentelemetry": {}
}`,
		},
	}

	for _, test := range testSuite {
		t.Run(test.title, func(t *testing.T) {
			data, err := json.MarshalIndent(test.cfg, "", "  ")
			assert.NoError(t, err)
			assert.Equal(t, test.jason, string(data))
		})
	}
}

func TestUnmarshalJSONConfig(t *testing.T) {
	testSuite := []struct {
		title  string
		jason  string
		result Config
	}{
		{
			title: "perses dev config",
			jason: `
{
  "security": {
    "readonly": false,
    "encryption_key": "=tW$56zytgB&3jN2E%7-+qrGZE?v6LCc",
    "enable_auth": true,
    "authorization": {
      "provider": {
        "native": {
          "guest_permissions": [
            {
              "actions": [
                "read"
              ],
              "scopes": [
                "*"
              ]
            },
            {
              "actions": [
                "create"
              ],
              "scopes": [
                "Project"
              ]
            }
          ]
        }
      }
    },
    "authentication": {
      "providers": {
        "enable_native": true
      }
    },
    "cors": {
      "enable": true,
      "allow_origins": ["https://github.com"],
      "allow_methods": ["GET", "POST"],
      "allow_headers": ["X-Custom-Header"],
      "allow_credentials": true,
      "expose_headers": ["Content-Encoding"],
      "max_age": 60
    }
  },
  "database": {
    "file": {
      "folder": "dev/local_db",
      "extension": "json"
    }
  },
  "frontend": {
    "default_user_preferences": {
      "timezone": "UTC",
      "rows_per_page": 25,
      "theme": "dark"
    },
    "auto_refresh": {
      "options": [
      "2s",
      "8s"
    ]
      },
    "important_dashboards": [
      {
        "project": "perses",
        "dashboard": "Demo"
      },
      {
        "project": "testing",
        "dashboard": "DuplicatePanels"
      },
      {
        "project": "Unknown",
        "dashboard": "Dashboard"
      }
    ],
    "information": "# Hello World\n## File Database setup"
  },
  "plugin": {
    "path": "plugins",
    "archive_paths": [
      "plugins-archive"
    ]
  },
  "provisioning": {
    "folders": [
      "dev/data"
    ],
    "interval": "1h"
  },
  "ephemeral_dashboard": {
    "cleanup_interval": "2h"
  }
}`,
			result: Config{
				Security: Security{
					Readonly:      false,
					EncryptionKey: "=tW$56zytgB&3jN2E%7-+qrGZE?v6LCc",
					EnableAuth:    true,
					Authentication: AuthenticationConfig{
						Providers: AuthenticationProviders{
							EnableNative: true,
						},
					},
					Authorization: AuthorizationConfig{
						Provider: AuthorizationProvider{
							Native: NativeAuthorizationProvider{
								Enable: false,
								GuestPermissions: []*role.Permission{
									{
										Actions: []role.Action{
											role.ReadAction,
										},
										Scopes: []role.Scope{
											role.WildcardScope,
										},
									},
									{
										Actions: []role.Action{
											role.CreateAction,
										},
										Scopes: []role.Scope{
											role.ProjectScope,
										},
									},
								},
							},
						},
					},
					CORS: CORSConfig{
						Enable:           true,
						AllowOrigins:     []string{"https://github.com"},
						AllowMethods:     []string{"GET", "POST"},
						AllowHeaders:     []string{"X-Custom-Header"},
						AllowCredentials: true,
						ExposeHeaders:    []string{"Content-Encoding"},
						MaxAge:           60,
					},
				},
				Database: Database{
					File: &File{
						Folder:    "dev/local_db",
						Extension: "json",
					},
				},
				Frontend: Frontend{
					ImportantDashboards: ImportantDashboards{
						{
							Dashboards: []DashboardSelector{
								{
									Project:   "perses",
									Dashboard: "Demo",
								},
								{
									Project:   "testing",
									Dashboard: "DuplicatePanels",
								},
								{
									Project:   "Unknown",
									Dashboard: "Dashboard",
								},
							},
						},
					},
					Information: "# Hello World\n## File Database setup",
					DefaultUserPreferences: &DefaultUserPreferences{
						Timezone:    "UTC",
						RowsPerPage: 25,
						Theme:       "dark",
					},
					AutoRefresh: AutoRefresh{
						Options: []common.DurationString{"2s", "8s"},
					},
				},
				Plugin: Plugin{
					Path:         "plugins",
					ArchivePaths: []string{"plugins-archive"},
				},
				Provisioning: ProvisioningConfig{
					Folders: []string{
						"dev/data",
					},
					Interval: common.Duration(defaultInterval),
				},
				EphemeralDashboard: EphemeralDashboard{
					Enable:          false,
					CleanupInterval: common.Duration(2 * time.Hour),
				},
			},
		},
	}
	for _, test := range testSuite {
		t.Run(test.title, func(t *testing.T) {
			c := Config{}
			assert.NoError(t, json.Unmarshal([]byte(test.jason), &c))
			assert.Equal(t, test.result, c)
		})
	}
}

func TestUnmarshalYAMLConfig(t *testing.T) {
	testSuite := []struct {
		title  string
		yamele string
		result Config
	}{
		{
			title: "perses dev config",
			yamele: `
security:
  readonly: false
  encryption_key: "=tW$56zytgB&3jN2E%7-+qrGZE?v6LCc"
  enable_auth: true
  authentication:
    providers:
      enable_native: true
  authorization:
    provider:
      native:
        guest_permissions:
          - actions:
              - read
            scopes:
              - "*"
          - actions:
              - create
            scopes:
              - Project
  cors:
    enable: true
    allow_origins:
      - https://github.com
    allow_methods:
      - GET
      - POST
    allow_headers:
      - X-Custom-Header
    allow_credentials: true
    expose_headers:
      - Content-Encoding
    max_age: 60

database:
  file:
    folder: "dev/local_db"
    extension: "json"

provisioning:
  folders:
  - "dev/data"

frontend:
  default_user_preferences:
    timezone: UTC
    rows_per_page: 25
    theme: dark
  important_dashboards:
    - project: "perses"
      dashboard: "Demo"
    - project: "testing"
      dashboard: "DuplicatePanels"
    - project: "Unknown"
      dashboard: "Dashboard"

  information: |-
    # Hello World
    ## File Database setup


ephemeral_dashboard:
  cleanup_interval: "2h"

plugin:
  path: "custom/plugins"
  archive_paths:
    - "custom/plugins/archive"
`,
			result: Config{
				Security: Security{
					Readonly: false,
					Cookie: Cookie{
						SameSite: SameSite(http.SameSiteLaxMode),
						Secure:   false,
					},
					EncryptionKey: secret.Hidden(hex.EncodeToString([]byte("=tW$56zytgB&3jN2E%7-+qrGZE?v6LCc"))),
					EnableAuth:    true,
					Authorization: AuthorizationConfig{
						Provider: AuthorizationProvider{
							Native: NativeAuthorizationProvider{
								Enable:                    true,
								CheckLatestUpdateInterval: common.Duration(defaultCacheInterval),
								GuestPermissions: []*role.Permission{
									{
										Actions: []role.Action{
											role.ReadAction,
										},
										Scopes: []role.Scope{
											role.WildcardScope,
										},
									},
									{
										Actions: []role.Action{
											role.CreateAction,
										},
										Scopes: []role.Scope{
											role.ProjectScope,
										},
									},
								},
							},
						},
					},
					Authentication: AuthenticationConfig{
						AccessTokenTTL:  common.Duration(DefaultAccessTokenTTL),
						RefreshTokenTTL: common.Duration(DefaultRefreshTokenTTL),
						DisableSignUp:   false,
						Providers: AuthenticationProviders{
							EnableNative: true,
						},
					},
					CORS: CORSConfig{
						Enable:           true,
						AllowOrigins:     []string{"https://github.com"},
						AllowMethods:     []string{"GET", "POST"},
						AllowHeaders:     []string{"X-Custom-Header"},
						AllowCredentials: true,
						ExposeHeaders:    []string{"Content-Encoding"},
						MaxAge:           60,
					},
					ContentSecurityPolicy: ContentSecurityPolicy{Policy: DefaultContentSecurityPolicy},
				},
				Database: Database{
					File: &File{
						Folder:    "dev/local_db",
						Extension: "json",
					},
				},
				Frontend: Frontend{
					ImportantDashboards: ImportantDashboards{
						{
							Dashboards: []DashboardSelector{
								{
									Project:   "perses",
									Dashboard: "Demo",
								},
								{
									Project:   "testing",
									Dashboard: "DuplicatePanels",
								},
								{
									Project:   "Unknown",
									Dashboard: "Dashboard",
								},
							},
						},
					},
					Information: "# Hello World\n## File Database setup",
					DefaultUserPreferences: &DefaultUserPreferences{
						Timezone:    "UTC",
						RowsPerPage: 25,
						Theme:       "dark",
					},
					AutoRefresh: AutoRefresh{
						Disable: false,
						Options: defaultAutoRefreshOptions,
					},
				},
				Plugin: Plugin{
					Path:         "custom/plugins",
					ArchivePaths: []string{"custom/plugins/archive"},
				},
				Provisioning: ProvisioningConfig{
					Folders: []string{
						"dev/data",
					},
					Interval: common.Duration(defaultInterval),
				},
				Datasource: DatasourceConfig{
					Proxy: DatasourceProxyConfig{
						HTTP: HTTPProxyConfig{
							MaxIdleConns:        DefaultHTTPProxyMaxIdleConns,
							MaxIdleConnsPerHost: DefaultHTTPProxyMaxIdleConnsPerHost,
							DefaultTimeout:      DefaultHTTPProxyTimeout,
							MaxTimeout:          DefaultHTTPProxyTimeout,
							SigV4:               SigV4ProxyConfig{MaxBodyBytes: DefaultSigV4MaxBodyBytes},
						},
					},
				},
				EphemeralDashboard: EphemeralDashboard{
					Enable:          false,
					CleanupInterval: common.Duration(2 * time.Hour),
				},
				Search: Search{
					CheckLatestUpdateInterval: common.Duration(defaultCacheInterval),
					ExcludedChars:             nil,
					IndexKeys:                 IndexKeys{Dashboard: []string{"metadata.name", "spec.display.name"}},
				},
			},
		},
	}
	for _, test := range testSuite {
		t.Run(test.title, func(t *testing.T) {
			c := Config{}
			assert.NoError(t, config.NewResolver[Config]().
				SetConfigData([]byte(test.yamele)).
				SetEnvPrefix("PERSES").
				Resolve(&c).
				Verify())
			assert.NoError(t, c.Verify())
			assert.Equal(t, test.result, c)
		})
	}
}

func TestUnmarshalJSONImportantDashboardGroups(t *testing.T) {
	c := Config{}

	assert.NoError(t, json.Unmarshal([]byte(`{
  "frontend": {
    "important_dashboards": [
      {
        "title": "Awesome First List",
        "description": "a long and useful description about my first list of dashboard",
        "dashboards": [
          {
            "project": "perses",
            "dashboard": "Demo"
          },
          {
            "project": "perses"
          }
        ]
      }
    ]
  }
}`), &c))

	assert.Equal(t, ImportantDashboards{
		{
			Title:       "Awesome First List",
			Description: "a long and useful description about my first list of dashboard",
			Dashboards: []DashboardSelector{
				{
					Project:   "perses",
					Dashboard: "Demo",
				},
				{
					Project: "perses",
				},
			},
		},
	}, c.Frontend.ImportantDashboards)
}

func TestResolveYAMLImportantDashboardGroups(t *testing.T) {
	c := Config{}

	assert.NoError(t, config.NewResolver[Config]().
		SetConfigData([]byte(`
frontend:
  important_dashboards:
    - title: "Awesome First List"
      description: "a long and useful description about my first list of dashboard"
      dashboards:
        - project: "perses"
          dashboard: "Demo"
        - project: "perses"
`)).
		SetEnvPrefix("PERSES").
		Resolve(&c).
		Verify())

	assert.Equal(t, ImportantDashboards{
		{
			Title:       "Awesome First List",
			Description: "a long and useful description about my first list of dashboard",
			Dashboards: []DashboardSelector{
				{
					Project:   "perses",
					Dashboard: "Demo",
				},
				{
					Project: "perses",
				},
			},
		},
	}, c.Frontend.ImportantDashboards)
}

func TestResolveEnvImportantDashboardGroups(t *testing.T) {
	t.Setenv("PERSES_FRONTEND_IMPORTANT_DASHBOARDS_0_TITLE", "Quick links")
	t.Setenv("PERSES_FRONTEND_IMPORTANT_DASHBOARDS_0_DASHBOARDS_0_PROJECT", "perses")
	t.Setenv("PERSES_FRONTEND_IMPORTANT_DASHBOARDS_0_DASHBOARDS_0_DASHBOARD", "Demo")
	t.Setenv("PERSES_FRONTEND_IMPORTANT_DASHBOARDS_0_DASHBOARDS_1_PROJECT", "testing")

	c := Config{}
	assert.NoError(t, config.NewResolver[Config]().
		SetEnvPrefix("PERSES").
		Resolve(&c).
		Verify())

	assert.Equal(t, ImportantDashboards{
		{
			Title: "Quick links",
			Dashboards: []DashboardSelector{
				{
					Project:   "perses",
					Dashboard: "Demo",
				},
				{
					Project: "testing",
				},
			},
		},
	}, c.Frontend.ImportantDashboards)
}

func TestImportantDashboardsErrors(t *testing.T) {
	testSuite := []struct {
		title      string
		yamele     string
		errMessage string
	}{
		{
			title: "mixed legacy and grouped formats",
			yamele: `
frontend:
  important_dashboards:
    - title: "A"
      dashboards:
        - project: "perses"
    - project: "perses"
      dashboard: "Demo"
`,
			errMessage: "frontend.important_dashboards: cannot mix the legacy selector format and the grouped format",
		},
		{
			title: "group without dashboards",
			yamele: `
frontend:
  important_dashboards:
    - title: "A"
`,
			errMessage: "frontend.important_dashboards[0]: at least one entry is required in 'dashboards'",
		},
		{
			title: "selector without project",
			yamele: `
frontend:
  important_dashboards:
    - dashboards:
        - project: "perses"
        - dashboard: "Demo"
`,
			errMessage: "frontend.important_dashboards[0].dashboards[1]: 'project' is required",
		},
	}
	for _, test := range testSuite {
		t.Run(test.title, func(t *testing.T) {
			c := Config{}
			err := config.NewResolver[Config]().
				SetConfigData([]byte(test.yamele)).
				Resolve(&c).
				Verify()
			assert.ErrorContains(t, err, test.errMessage)
		})
	}
}

func TestUnmarshalJSONImportantDashboardsMixedFormats(t *testing.T) {
	c := Config{}
	err := json.Unmarshal([]byte(`{"frontend": {"important_dashboards": [
  {"title": "A", "dashboards": [{"project": "perses"}]},
  {"project": "perses", "dashboard": "Demo"}
]}}`), &c)
	assert.ErrorContains(t, err, "cannot mix the legacy selector format and the grouped format")
}

func TestDefaultUserPreferencesVerify(t *testing.T) {
	testSuite := []struct {
		name        string
		preferences DefaultUserPreferences
		errMessage  string
	}{
		{
			name:        "valid preferences",
			preferences: DefaultUserPreferences{Timezone: "UTC", RowsPerPage: 25, Theme: "dark"},
		},
		{
			name:        "invalid timezone",
			preferences: DefaultUserPreferences{Timezone: "not-a-timezone"},
			errMessage:  "invalid frontend.default_user_preferences.timezone",
		},
		{
			name:        "unsupported rows per page",
			preferences: DefaultUserPreferences{RowsPerPage: 20},
			errMessage:  "frontend.default_user_preferences.rows_per_page must be one of: 10, 25, 50, 100",
		},
		{
			name:        "invalid theme",
			preferences: DefaultUserPreferences{Theme: "system"},
			errMessage:  "frontend.default_user_preferences.theme must be one of: light, dark",
		},
	}

	for _, test := range testSuite {
		t.Run(test.name, func(t *testing.T) {
			err := test.preferences.Verify()
			if len(test.errMessage) == 0 {
				assert.NoError(t, err)
				return
			}
			assert.ErrorContains(t, err, test.errMessage)
		})
	}
}

func TestDefaultUserPreferencesVerifyDefaults(t *testing.T) {
	preferences := DefaultUserPreferences{}

	assert.NoError(t, preferences.Verify())
	assert.Equal(t, defaultRowsPerPage, preferences.RowsPerPage)
	assert.Equal(t, LightTheme, preferences.Theme)
}

func TestResolveDefaultUserPreferences(t *testing.T) {
	testSuite := []struct {
		name       string
		configData string
		expected   *DefaultUserPreferences
		errMessage string
	}{
		{
			name: "resolves IANA timezone and defaults theme",
			configData: `
frontend:
  default_user_preferences:
    timezone: Europe/Berlin
    rows_per_page: 50
`,
			expected: &DefaultUserPreferences{
				Timezone:    "Europe/Berlin",
				RowsPerPage: 50,
				Theme:       LightTheme,
			},
		},
		{
			name: "resolves local timezone",
			configData: `
frontend:
  default_user_preferences:
    timezone: local
`,
			expected: &DefaultUserPreferences{
				Timezone:    "local",
				RowsPerPage: defaultRowsPerPage,
				Theme:       LightTheme,
			},
		},
		{
			name: "rejects invalid timezone",
			configData: `
frontend:
  default_user_preferences:
    timezone: not-a-timezone
`,
			errMessage: "invalid frontend.default_user_preferences.timezone",
		},
	}

	for _, test := range testSuite {
		t.Run(test.name, func(t *testing.T) {
			resolvedConfig := Config{}
			err := config.NewResolver[Config]().
				SetConfigData([]byte(test.configData)).
				SetEnvPrefix("PERSES").
				Resolve(&resolvedConfig).
				Verify()
			if len(test.errMessage) > 0 {
				assert.ErrorContains(t, err, test.errMessage)
				return
			}
			assert.NoError(t, err)
			assert.Equal(t, test.expected, resolvedConfig.Frontend.DefaultUserPreferences)
		})
	}
}

func TestResolveExperimental(t *testing.T) {
	testSuite := []struct {
		name       string
		configData string
		env        map[string]string
		expected   *Experimental
	}{
		{
			name:     "no experimental feature by default",
			expected: nil,
		},
		{
			name: "enables the next components from the config file",
			configData: `
experimental:
  enable_next_components: true
`,
			expected: &Experimental{EnableNextComponents: true},
		},
		{
			name: "enables the next components from the environment variables",
			env: map[string]string{
				"PERSES_EXPERIMENTAL_ENABLE_NEXT_COMPONENTS": "true",
			},
			expected: &Experimental{EnableNextComponents: true},
		},
	}

	for _, test := range testSuite {
		t.Run(test.name, func(t *testing.T) {
			for key, value := range test.env {
				t.Setenv(key, value)
			}
			resolvedConfig := Config{}
			err := config.NewResolver[Config]().
				SetConfigData([]byte(test.configData)).
				SetEnvPrefix("PERSES").
				Resolve(&resolvedConfig).
				Verify()
			assert.NoError(t, err)
			assert.Equal(t, test.expected, resolvedConfig.Experimental)
		})
	}
}

func TestResolveLogo(t *testing.T) {
	testSuite := []struct {
		name       string
		configData string
		env        map[string]string
		expected   *Logo
		errMessage string
	}{
		{
			name:     "no logo by default",
			expected: nil,
		},
		{
			name: "resolves the logo from the config file",
			configData: `
frontend:
  logo:
    navbar_url: https://example.com/navbar-logo.svg
    sign_in_url: /static/sign-in-logo.png
`,
			expected: &Logo{
				NavbarURL: "https://example.com/navbar-logo.svg",
				SignInURL: "/static/sign-in-logo.png",
			},
		},
		{
			name: "resolves the logo from the environment variables",
			env: map[string]string{
				"PERSES_FRONTEND_LOGO_NAVBAR_URL": "https://example.com/navbar-logo.svg",
			},
			expected: &Logo{
				NavbarURL: "https://example.com/navbar-logo.svg",
			},
		},
		{
			name: "rejects an unsupported scheme",
			configData: `
frontend:
  logo:
    navbar_url: javascript:alert(1)
`,
			errMessage: "invalid frontend.logo.navbar_url",
		},
	}

	for _, test := range testSuite {
		t.Run(test.name, func(t *testing.T) {
			for key, value := range test.env {
				t.Setenv(key, value)
			}
			resolvedConfig := Config{}
			err := config.NewResolver[Config]().
				SetConfigData([]byte(test.configData)).
				SetEnvPrefix("PERSES").
				Resolve(&resolvedConfig).
				Verify()
			if len(test.errMessage) > 0 {
				assert.ErrorContains(t, err, test.errMessage)
				return
			}
			assert.NoError(t, err)
			assert.Equal(t, test.expected, resolvedConfig.Frontend.Logo)
		})
	}
}

func TestResolveDatasourceHTTPProxy(t *testing.T) {
	testSuite := []struct {
		name       string
		configData string
		expected   HTTPProxyConfig
		errMessage string
	}{
		{
			name:       "defaults",
			configData: ``,
			expected: HTTPProxyConfig{
				MaxConnsPerHost:     0,
				MaxIdleConns:        DefaultHTTPProxyMaxIdleConns,
				MaxIdleConnsPerHost: DefaultHTTPProxyMaxIdleConnsPerHost,
				DefaultTimeout:      DefaultHTTPProxyTimeout,
				SigV4:               SigV4ProxyConfig{MaxBodyBytes: DefaultSigV4MaxBodyBytes},
				MaxTimeout:          DefaultHTTPProxyTimeout,
			},
		},
		{
			name: "resolves max_conns_per_host",
			configData: `
datasource:
  proxy:
    http:
      max_conns_per_host: 50
`,
			expected: HTTPProxyConfig{
				MaxConnsPerHost:     50,
				MaxIdleConns:        DefaultHTTPProxyMaxIdleConns,
				MaxIdleConnsPerHost: DefaultHTTPProxyMaxIdleConnsPerHost,
				DefaultTimeout:      DefaultHTTPProxyTimeout,
				SigV4:               SigV4ProxyConfig{MaxBodyBytes: DefaultSigV4MaxBodyBytes},
				MaxTimeout:          DefaultHTTPProxyTimeout,
			},
		},
		{
			name: "resolves idle connection limits",
			configData: `
datasource:
  proxy:
    http:
      max_idle_conns: 20
      max_idle_conns_per_host: 2
`,
			expected: HTTPProxyConfig{
				MaxIdleConns:        20,
				MaxIdleConnsPerHost: 2,
				DefaultTimeout:      DefaultHTTPProxyTimeout,
				SigV4:               SigV4ProxyConfig{MaxBodyBytes: DefaultSigV4MaxBodyBytes},
				MaxTimeout:          DefaultHTTPProxyTimeout,
			},
		},
		{
			name: "resolves timeouts",
			configData: `
datasource:
  proxy:
    http:
      default_timeout: 10s
      max_timeout: 1m
`,
			expected: HTTPProxyConfig{
				MaxIdleConns:        DefaultHTTPProxyMaxIdleConns,
				MaxIdleConnsPerHost: DefaultHTTPProxyMaxIdleConnsPerHost,
				DefaultTimeout:      common.Duration(10 * time.Second),
				SigV4:               SigV4ProxyConfig{MaxBodyBytes: DefaultSigV4MaxBodyBytes},
				MaxTimeout:          common.Duration(time.Minute),
			},
		},
		{
			name: "max_timeout defaults to default_timeout",
			configData: `
datasource:
  proxy:
    http:
      default_timeout: 1m
`,
			expected: HTTPProxyConfig{
				MaxIdleConns:        DefaultHTTPProxyMaxIdleConns,
				MaxIdleConnsPerHost: DefaultHTTPProxyMaxIdleConnsPerHost,
				DefaultTimeout:      common.Duration(time.Minute),
				SigV4:               SigV4ProxyConfig{MaxBodyBytes: DefaultSigV4MaxBodyBytes},
				MaxTimeout:          common.Duration(time.Minute),
			},
		},
		{
			name: "only max_timeout is set",
			configData: `
datasource:
  proxy:
    http:
      max_timeout: 2m
`,
			expected: HTTPProxyConfig{
				MaxIdleConns:        DefaultHTTPProxyMaxIdleConns,
				MaxIdleConnsPerHost: DefaultHTTPProxyMaxIdleConnsPerHost,
				DefaultTimeout:      DefaultHTTPProxyTimeout,
				SigV4:               SigV4ProxyConfig{MaxBodyBytes: DefaultSigV4MaxBodyBytes},
				MaxTimeout:          common.Duration(2 * time.Minute),
			},
		},
		{
			name: "resolves sigv4",
			configData: `
datasource:
  proxy:
    http:
      sigv4:
        allow_default_credentials: true
        max_body_bytes: 1048576
`,
			expected: HTTPProxyConfig{
				MaxIdleConns:        DefaultHTTPProxyMaxIdleConns,
				MaxIdleConnsPerHost: DefaultHTTPProxyMaxIdleConnsPerHost,
				DefaultTimeout:      DefaultHTTPProxyTimeout,
				MaxTimeout:          DefaultHTTPProxyTimeout,
				SigV4:               SigV4ProxyConfig{AllowDefaultCredentials: true, MaxBodyBytes: 1048576},
			},
		},
		{
			name: "rejects default_timeout greater than max_timeout",
			configData: `
datasource:
  proxy:
    http:
      default_timeout: 1m
      max_timeout: 10s
`,
			errMessage: "datasource.proxy.http.default_timeout (1m) cannot be greater than datasource.proxy.http.max_timeout (10s)",
		},
		{
			name: "default_timeout follows max_timeout when only max_timeout is set lower than the default value",
			configData: `
datasource:
  proxy:
    http:
      max_timeout: 10s
`,
			expected: HTTPProxyConfig{
				MaxIdleConns:        DefaultHTTPProxyMaxIdleConns,
				MaxIdleConnsPerHost: DefaultHTTPProxyMaxIdleConnsPerHost,
				DefaultTimeout:      common.Duration(10 * time.Second),
				SigV4:               SigV4ProxyConfig{MaxBodyBytes: DefaultSigV4MaxBodyBytes},
				MaxTimeout:          common.Duration(10 * time.Second),
			},
		},
		{
			name: "rejects default_timeout explicitly set greater than max_timeout",
			configData: `
datasource:
  proxy:
    http:
      default_timeout: 30s
      max_timeout: 10s
`,
			errMessage: "datasource.proxy.http.default_timeout (30s) cannot be greater than datasource.proxy.http.max_timeout (10s)",
		},
		{
			name: "rejects negative max_conns_per_host",
			configData: `
datasource:
  proxy:
    http:
      max_conns_per_host: -1
`,
			errMessage: "datasource.proxy.http.max_conns_per_host cannot be negative",
		},
		{
			name: "rejects negative max_idle_conns",
			configData: `
datasource:
  proxy:
    http:
      max_idle_conns: -1
`,
			errMessage: "datasource.proxy.http.max_idle_conns cannot be negative",
		},
		{
			name: "rejects negative max_idle_conns_per_host",
			configData: `
datasource:
  proxy:
    http:
      max_idle_conns_per_host: -1
`,
			errMessage: "datasource.proxy.http.max_idle_conns_per_host cannot be negative",
		},
	}

	for _, test := range testSuite {
		t.Run(test.name, func(t *testing.T) {
			resolvedConfig := Config{}
			err := config.NewResolver[Config]().
				SetConfigData([]byte(test.configData)).
				SetEnvPrefix("PERSES").
				Resolve(&resolvedConfig).
				Verify()
			if len(test.errMessage) > 0 {
				assert.ErrorContains(t, err, test.errMessage)
				return
			}
			assert.NoError(t, err)
			assert.Equal(t, test.expected, resolvedConfig.Datasource.Proxy.HTTP)
		})
	}
}

func TestEphemeralDashboardVerify(t *testing.T) {
	testSuite := []struct {
		title           string
		ephemeralConfig EphemeralDashboard
		expectedErrMsg  string
	}{
		{
			title:           "no max ttl",
			ephemeralConfig: EphemeralDashboard{Enable: true},
		},
		{
			title:           "positive max ttl",
			ephemeralConfig: EphemeralDashboard{Enable: true, MaxTTL: common.Duration(24 * time.Hour)},
		},
		{
			title:           "negative max ttl",
			ephemeralConfig: EphemeralDashboard{Enable: true, MaxTTL: common.Duration(-time.Hour)},
			expectedErrMsg:  "max_ttl cannot be negative",
		},
	}
	for _, test := range testSuite {
		t.Run(test.title, func(t *testing.T) {
			err := test.ephemeralConfig.Verify()
			if len(test.expectedErrMsg) > 0 {
				assert.EqualError(t, err, test.expectedErrMsg)
				return
			}
			assert.NoError(t, err)
		})
	}
}

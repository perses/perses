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

package proxy

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/http/httptest"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/labstack/echo/v5"
	"github.com/perses/perses/internal/api/authorization"
	"github.com/perses/perses/internal/api/crypto"
	"github.com/perses/perses/internal/api/impl/proxy/proxytest"
	"github.com/perses/perses/internal/api/interface/v1/dashboard"
	"github.com/perses/perses/internal/api/interface/v1/datasource"
	"github.com/perses/perses/internal/api/interface/v1/globaldatasource"
	"github.com/perses/perses/internal/api/interface/v1/globalsecret"
	"github.com/perses/perses/internal/api/interface/v1/secret"
	"github.com/perses/perses/internal/api/route"
	"github.com/perses/perses/internal/api/secretfile"
	"github.com/perses/perses/pkg/model/api/config"
	v1 "github.com/perses/perses/pkg/model/api/v1"
	"github.com/perses/perses/pkg/model/api/v1/role"
	secretModel "github.com/perses/perses/pkg/model/api/v1/secret"
	datasourceSpec "github.com/perses/spec/go/datasource"
	"github.com/sirupsen/logrus"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// benchResponse is ~2KB, the order of magnitude of a small Prometheus query response.
var benchResponse = []byte(`{"status":"success","data":{"resultType":"vector","result":[` +
	strings.Repeat(`{"metric":{"__name__":"up","job":"prometheus"},"value":[1700000000,"1"]},`, 25) + `{}]}}`)

// benchLargeResponse is the response of the path /large: 1MiB, like a large range query.
var benchLargeResponse = bytes.Repeat([]byte("0"), 1<<20)

// benchQueryRangeBody is a ~1KB form body, like a range query sent by the Prometheus plugin.
var benchQueryRangeBody = "query=" + strings.Repeat("sum(rate(http_requests_total{job%3D%22api%22}[5m]))%2B", 18) + "&start=1700000000&end=1700003600&step=15"

// benchAllowedEndpoints are the endpoints allowed by the Prometheus plugin (see docs/cli.md), followed by the ones
// used by the benchmark. The endpoint matched by most requests is near the end of the list, the worst case.
const benchAllowedEndpoints = `[
	{"endpointPattern":"/api/v1/labels","method":"POST"},
	{"endpointPattern":"/api/v1/series","method":"POST"},
	{"endpointPattern":"/api/v1/metadata","method":"GET"},
	{"endpointPattern":"/api/v1/query","method":"POST"},
	{"endpointPattern":"/api/v1/query_range","method":"POST"},
	{"endpointPattern":"/api/v1/label/([a-zA-Z0-9_-]+)/values","method":"GET"},
	{"endpointPattern":"/api/v1/query","method":"GET"},
	{"endpointPattern":"/large","method":"GET"}
]`

const (
	benchProject    = "bench"
	benchDashboard  = "bench"
	benchSecretName = "bench"
	// benchDatasource is the name of the datasources using the secret.
	benchDatasource = "prom-auth"
	// benchDatasourceNoSecret is the name of the project datasource without secret.
	benchDatasourceNoSecret = "prom"
	// benchDatasourceSigV4 is the name of the project datasource using the secret of kind sigv4.
	benchDatasourceSigV4 = "prom-sigv4"
	benchSigV4SecretName = "bench-sigv4"
	benchSigV4Region     = "eu-west-3"
	benchSigV4Service    = "aps"
	benchSigV4AccessKey  = "AKIDBENCH"
	benchSigV4SecretKey  = "bench-secret-key"
)

// benchDatasourceSpec returns the spec of a Prometheus datasource, as stored or sent by the UI.
// secret is the name of its secret, or empty for a datasource without secret.
func benchDatasourceSpec(url string, secret string) string {
	secretField := ""
	if len(secret) > 0 {
		secretField = fmt.Sprintf(`,"secret":%q`, secret)
	}
	return fmt.Sprintf(`{"default":false,"plugin":{"kind":"PrometheusDatasource","spec":{"proxy":{"kind":"HTTPProxy","spec":{`+
		`"url":%q,"allowedEndpoints":%s,"headers":{"X-Scope-OrgID":"bench","X-Bench":"true"}%s}}}}}`,
		url, benchAllowedEndpoints, secretField)
}

// benchAuthorization is an authorization enabled and granting every permission.
// The native authorization has its own benchmarks; here, only the cost of the permission checks of the proxy matters.
type benchAuthorization struct {
	authorization.Authorization
}

func (benchAuthorization) IsEnabled() bool     { return true }
func (benchAuthorization) IsNativeAuthz() bool { return true }
func (benchAuthorization) HasPermission(_ *echo.Context, _ role.Action, _ string, _ role.Scope) bool {
	return true
}

// benchStore keeps the resources as JSON, like a database, and decodes them on each Get. Returning a fresh copy matters:
// the proxy decrypts the secret in place.
type benchStore map[string][]byte

func (s benchStore) put(tb testing.TB, key string, resource any) {
	tb.Helper()
	data, err := json.Marshal(resource)
	require.NoError(tb, err)
	s[key] = data
}

func benchGet[T any](s benchStore, key string) (*T, error) {
	data, ok := s[key]
	if !ok {
		return nil, fmt.Errorf("resource %q not found", key)
	}
	resource := new(T)
	if err := json.Unmarshal(data, resource); err != nil {
		return nil, err
	}
	return resource, nil
}

type benchDatasourceDAO struct {
	datasource.DAO
	store benchStore
}

func (d *benchDatasourceDAO) Get(project string, name string) (*v1.Datasource, error) {
	return benchGet[v1.Datasource](d.store, project+"/"+name)
}

type benchGlobalDatasourceDAO struct {
	globaldatasource.DAO
	store benchStore
}

func (d *benchGlobalDatasourceDAO) Get(name string) (*v1.GlobalDatasource, error) {
	return benchGet[v1.GlobalDatasource](d.store, name)
}

type benchDashboardDAO struct {
	dashboard.DAO
	store benchStore
}

func (d *benchDashboardDAO) Get(project string, name string) (*v1.Dashboard, error) {
	return benchGet[v1.Dashboard](d.store, project+"/"+name)
}

type benchSecretDAO struct {
	secret.DAO
	store benchStore
}

func (d *benchSecretDAO) Get(project string, name string) (*v1.Secret, error) {
	return benchGet[v1.Secret](d.store, project+"/"+name)
}

type benchGlobalSecretDAO struct {
	globalsecret.DAO
	store benchStore
}

func (d *benchGlobalSecretDAO) Get(name string) (*v1.GlobalSecret, error) {
	return benchGet[v1.GlobalSecret](d.store, name)
}

// benchDatasourceServer is the fake datasource. It records the path and the Authorization header of the last request.
type benchDatasourceServer struct {
	*httptest.Server
	mutex         sync.Mutex
	path          string
	authorization string
	// newConnections counts the connections opened by the proxy to the datasource.
	newConnections atomic.Int64
	// keepRequests makes the server keep the last request and its body, to verify them in the tests. The benchmarks
	// don't set it, so the server doesn't spend time and memory keeping them.
	keepRequests atomic.Bool
	request      *http.Request
	body         []byte
}

func newBenchDatasourceServer(tb testing.TB, keepAlive bool) *benchDatasourceServer {
	tb.Helper()
	s := &benchDatasourceServer{}
	s.Server = httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if s.keepRequests.Load() {
			body, _ := io.ReadAll(r.Body)
			s.mutex.Lock()
			s.request, s.body = r.Clone(context.Background()), body
			s.mutex.Unlock()
		} else {
			_, _ = io.Copy(io.Discard, r.Body)
		}
		s.mutex.Lock()
		s.path = r.URL.Path
		s.authorization = r.Header.Get("Authorization")
		s.mutex.Unlock()
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path == "/large" {
			_, _ = w.Write(benchLargeResponse)
			return
		}
		_, _ = w.Write(benchResponse)
	}))
	// Without keep-alive, the server closes the connection after the response, so the connections of the transports
	// created for each request don't pile up until their idle timeout.
	s.Config.SetKeepAlivesEnabled(keepAlive)
	// When the server is closed at the end of a run, the transports may still be dialing connections in the background.
	// The resulting errors are expected and would only pollute the benchmark output.
	s.Config.ErrorLog = log.New(io.Discard, "", 0)
	s.Config.ConnState = func(_ net.Conn, state http.ConnState) {
		if state == http.StateNew {
			s.newConnections.Add(1)
		}
	}
	s.Start()
	tb.Cleanup(s.Close)
	return s
}

func (s *benchDatasourceServer) lastPath() string {
	s.mutex.Lock()
	defer s.mutex.Unlock()
	return s.path
}

func (s *benchDatasourceServer) lastAuthorization() string {
	s.mutex.Lock()
	defer s.mutex.Unlock()
	return s.authorization
}

// lastRequest returns the last request received and its body, when keepRequests is set.
func (s *benchDatasourceServer) lastRequest() (*http.Request, []byte) {
	s.mutex.Lock()
	defer s.mutex.Unlock()
	return s.request, s.body
}

// benchResponseWriter keeps the status and the size of the response, without buffering the body like
// httptest.ResponseRecorder does: buffering 1MiB would be measured as a cost of the proxy.
type benchResponseWriter struct {
	header  http.Header
	status  int
	written int
}

func newBenchResponseWriter() *benchResponseWriter {
	return &benchResponseWriter{header: http.Header{}}
}

func (w *benchResponseWriter) Header() http.Header { return w.header }

func (w *benchResponseWriter) WriteHeader(status int) {
	if w.status == 0 {
		w.status = status
	}
}

func (w *benchResponseWriter) Write(b []byte) (int, error) {
	w.WriteHeader(http.StatusOK)
	w.written += len(b)
	return len(b), nil
}

func (w *benchResponseWriter) Flush() {}

type benchRoute int

const (
	benchProjectRoute benchRoute = iota
	benchProjectNoSecretRoute
	benchGlobalRoute
	benchDashboardRoute
	benchUnsavedRoute
	benchProjectSigV4Route
)

type benchQuery int

const (
	benchGetQuery benchQuery = iota
	benchPostQueryRange
	benchGetLarge
)

type benchCase struct {
	name     string
	route    benchRoute
	query    benchQuery
	parallel bool
}

var benchCases = []benchCase{
	{name: "project/no-secret/get-query", route: benchProjectNoSecretRoute, query: benchGetQuery},
	{name: "project/secret/get-query", route: benchProjectRoute, query: benchGetQuery},
	{name: "project/secret/get-query/parallel", route: benchProjectRoute, query: benchGetQuery, parallel: true},
	{name: "project/secret/post-query-range", route: benchProjectRoute, query: benchPostQueryRange},
	{name: "project/secret/get-large-response", route: benchProjectRoute, query: benchGetLarge},
	{name: "global/secret/get-query", route: benchGlobalRoute, query: benchGetQuery},
	{name: "dashboard/secret/get-query", route: benchDashboardRoute, query: benchGetQuery},
	{name: "unsaved/secret/post-query", route: benchUnsavedRoute, query: benchGetQuery},
	// The SigV4 cases come last, so the cases before are measured in the same conditions as before they were added.
	{name: "project/sigv4/get-query", route: benchProjectSigV4Route, query: benchGetQuery},
	{name: "project/sigv4/post-query-range", route: benchProjectSigV4Route, query: benchPostQueryRange},
}

// benchAuth is the authentication of the requests sent to the datasource.
type benchAuth int

const (
	benchNoAuth benchAuth = iota
	benchBasicAuth
	benchSigV4Auth
)

func (c benchCase) auth() benchAuth {
	switch c.route {
	case benchProjectNoSecretRoute:
		return benchNoAuth
	case benchProjectSigV4Route:
		return benchSigV4Auth
	default:
		return benchBasicAuth
	}
}

func (c benchCase) wantPath() string {
	switch c.query {
	case benchPostQueryRange:
		return "/api/v1/query_range"
	case benchGetLarge:
		return "/large"
	default:
		return "/api/v1/query"
	}
}

func (c benchCase) wantResponseSize() int {
	if c.query == benchGetLarge {
		return len(benchLargeResponse)
	}
	return len(benchResponse)
}

// proxyBench is the datasource proxy endpoint of a case, mounted on its echo routes, with the fake datasource it
// forwards the requests to.
type proxyBench struct {
	e          *echo.Echo
	datasource *benchDatasourceServer
	newRequest func() *http.Request
}

// newProxyBench builds the endpoint like the server does, with in-memory resources:
// - a project datasource with and without secret, a global datasource, and a dashboard with a local datasource,
// - a project and a global basicAuth secret, stored encrypted.
// benchDashboardPanels is the number of panels of the dashboard of the dashboard case.
const benchDashboardPanels = 20

// benchDashboardJSON returns the dashboard of the dashboard case, as stored in the database: the proxy decodes the
// whole dashboard to find its datasource, so the dashboard has as many panels as a usual one, in a grid.
func benchDashboardJSON(tb testing.TB, datasourceURL string) []byte {
	tb.Helper()
	panels := make(map[string]any, benchDashboardPanels)
	items := make([]any, 0, benchDashboardPanels)
	for i := range benchDashboardPanels {
		name := fmt.Sprintf("panel%d", i)
		panels[name] = map[string]any{"kind": "Panel", "spec": map[string]any{
			"display": map[string]any{"name": fmt.Sprintf("Panel %d", i), "description": "Free space of the filesystems"},
			"plugin": map[string]any{"kind": "TimeSeriesChart", "spec": map[string]any{
				"legend": map[string]any{"position": "bottom", "mode": "table", "values": []string{"last", "max"}},
				"yAxis":  map[string]any{"format": map[string]any{"unit": "percent-decimal"}},
			}},
			"queries": []any{map[string]any{"kind": "TimeSeriesQuery", "spec": map[string]any{"plugin": map[string]any{
				"kind": "PrometheusTimeSeriesQuery", "spec": map[string]any{
					"datasource":       map[string]any{"kind": "PrometheusDatasource", "name": benchDatasource},
					"seriesNameFormat": "{{device}} {{instance}}",
					"query": `1 - node_filesystem_free_bytes{job="$job",instance=~"$instance",fstype!="rootfs"}` +
						` / node_filesystem_size_bytes{job="$job",instance=~"$instance"}`,
				},
			}}}},
		}}
		items = append(items, map[string]any{
			"x": (i % 2) * 12, "y": (i / 2) * 6, "width": 12, "height": 6,
			"content": map[string]any{"$ref": "#/spec/panels/" + name},
		})
	}
	dashboardResource := map[string]any{
		"kind":     v1.KindDashboard,
		"metadata": v1.NewProjectMetadata(benchProject, benchDashboard),
		"spec": map[string]any{
			"display":     map[string]any{"name": "Node exporter"},
			"datasources": map[string]any{benchDatasource: json.RawMessage(benchDatasourceSpec(datasourceURL, benchSecretName))},
			"panels":      panels,
			"layouts": []any{map[string]any{"kind": "Grid", "spec": map[string]any{
				"display": map[string]any{"title": "Filesystems", "collapse": map[string]any{"open": true}},
				"items":   items,
			}}},
			"duration": "1h",
		},
	}
	data, err := json.Marshal(dashboardResource)
	require.NoError(tb, err)
	return data
}

// benchProxyConfig returns the defaults applied when Perses loads its configuration, except the number of idle
// connections kept per datasource, in total and per host: the parallel case sends GOMAXPROCS requests at once. With
// fewer idle connections than requests in flight, the transport would close the extra connections after each response
// and open new ones: the case would measure the opening of connections instead of the proxy, and exhaust the local
// ports on the large machines.
func benchProxyConfig(tb testing.TB) config.DatasourceConfig {
	tb.Helper()
	workers := runtime.GOMAXPROCS(0)
	cfg := config.DatasourceConfig{}
	cfg.Proxy.HTTP.MaxIdleConns = max(config.DefaultHTTPProxyMaxIdleConns, workers)
	cfg.Proxy.HTTP.MaxIdleConnsPerHost = max(config.DefaultHTTPProxyMaxIdleConnsPerHost, workers)
	require.NoError(tb, cfg.Proxy.HTTP.Verify())
	return cfg
}

// proxyBenchSetups counts the calls to newProxyBench.
var proxyBenchSetups atomic.Int64

func newProxyBench(tb testing.TB, c benchCase) *proxyBench {
	tb.Helper()
	proxyBenchSetups.Add(1)

	// The proxy doesn't log anything on success, but a misconfigured case must not flood the output.
	previousOutput := logrus.StandardLogger().Out
	logrus.SetOutput(io.Discard)
	tb.Cleanup(func() { logrus.SetOutput(previousOutput) })

	// An unsaved datasource gets a new transport for each request: its connections are never reused.
	server := newBenchDatasourceServer(tb, c.route != benchUnsavedRoute)

	key := hex.EncodeToString([]byte("0123456789abcdef0123456789abcdef"))
	cryptoService, _, err := crypto.New(config.Security{EncryptionKey: secretModel.Hidden(key)})
	require.NoError(tb, err)

	secretSpec := v1.SecretSpec{BasicAuth: &secretModel.BasicAuth{Username: "perses", Password: "a-password"}}
	require.NoError(tb, cryptoService.Encrypt(&secretSpec))
	sigV4SecretSpec := v1.SecretSpec{SigV4: &secretModel.SigV4{
		Region: benchSigV4Region, ServiceName: benchSigV4Service, AccessKey: benchSigV4AccessKey, SecretKey: benchSigV4SecretKey,
	}}
	require.NoError(tb, cryptoService.Encrypt(&sigV4SecretSpec))

	var spec, specNoSecret, specSigV4 v1.Datasource
	require.NoError(tb, json.Unmarshal([]byte(benchDatasourceSpec(server.URL, benchSecretName)), &spec.Spec))
	require.NoError(tb, json.Unmarshal([]byte(benchDatasourceSpec(server.URL, "")), &specNoSecret.Spec))
	require.NoError(tb, json.Unmarshal([]byte(benchDatasourceSpec(server.URL, benchSigV4SecretName)), &specSigV4.Spec))

	datasources, globalDatasources, dashboards, secrets, globalSecrets := benchStore{}, benchStore{}, benchStore{}, benchStore{}, benchStore{}
	datasources.put(tb, benchProject+"/"+benchDatasource, &v1.Datasource{
		Kind: v1.KindDatasource, Metadata: *v1.NewProjectMetadata(benchProject, benchDatasource), Spec: spec.Spec,
	})
	datasources.put(tb, benchProject+"/"+benchDatasourceNoSecret, &v1.Datasource{
		Kind: v1.KindDatasource, Metadata: *v1.NewProjectMetadata(benchProject, benchDatasourceNoSecret), Spec: specNoSecret.Spec,
	})
	datasources.put(tb, benchProject+"/"+benchDatasourceSigV4, &v1.Datasource{
		Kind: v1.KindDatasource, Metadata: *v1.NewProjectMetadata(benchProject, benchDatasourceSigV4), Spec: specSigV4.Spec,
	})
	globalDatasources.put(tb, benchDatasource, &v1.GlobalDatasource{
		Kind: v1.KindGlobalDatasource, Metadata: *v1.NewMetadata(benchDatasource), Spec: spec.Spec,
	})
	dashboards[benchProject+"/"+benchDashboard] = benchDashboardJSON(tb, server.URL)
	secrets.put(tb, benchProject+"/"+benchSecretName, &v1.Secret{
		Kind: v1.KindSecret, Metadata: *v1.NewProjectMetadata(benchProject, benchSecretName), Spec: secretSpec,
	})
	secrets.put(tb, benchProject+"/"+benchSigV4SecretName, &v1.Secret{
		Kind: v1.KindSecret, Metadata: *v1.NewProjectMetadata(benchProject, benchSigV4SecretName), Spec: sigV4SecretSpec,
	})
	globalSecrets.put(tb, benchSecretName, &v1.GlobalSecret{
		Kind: v1.KindGlobalSecret, Metadata: *v1.NewMetadata(benchSecretName), Spec: secretSpec,
	})

	endpoint := New(benchProxyConfig(tb), &benchDashboardDAO{store: dashboards}, &benchSecretDAO{store: secrets},
		&benchGlobalSecretDAO{store: globalSecrets}, &benchDatasourceDAO{store: datasources},
		&benchGlobalDatasourceDAO{store: globalDatasources}, cryptoService, secretfile.New(nil),
		// The fake datasource runs on the loopback interface, denied by default.
		proxytest.NewLoopbackGuard(tb), benchAuthorization{}, nil, false)

	e := echo.New()
	group := &route.Group{Path: "/proxy"}
	endpoint.CollectRoutes(group)
	echoGroup := e.Group(group.Path)
	for _, r := range group.Routes {
		r.Register(echoGroup)
	}

	return &proxyBench{e: e, datasource: server, newRequest: benchRequestFunc(tb, c, specNoSecret.Spec)}
}

// benchRequestFunc returns the function building the request of the case, as sent by the browser.
func benchRequestFunc(tb testing.TB, c benchCase, unsavedSpec datasourceSpec.Spec) func() *http.Request {
	tb.Helper()
	method, path, body, contentType := http.MethodGet, "/api/v1/query?query=up", "", ""
	switch c.query {
	case benchPostQueryRange:
		method, path, body, contentType = http.MethodPost, "/api/v1/query_range", benchQueryRangeBody, "application/x-www-form-urlencoded"
	case benchGetLarge:
		path = "/large"
	}

	var target string
	switch c.route {
	case benchProjectNoSecretRoute:
		target = fmt.Sprintf("/proxy/projects/%s/datasources/%s%s", benchProject, benchDatasourceNoSecret, path)
	case benchProjectRoute:
		target = fmt.Sprintf("/proxy/projects/%s/datasources/%s%s", benchProject, benchDatasource, path)
	case benchProjectSigV4Route:
		target = fmt.Sprintf("/proxy/projects/%s/datasources/%s%s", benchProject, benchDatasourceSigV4, path)
	case benchGlobalRoute:
		target = fmt.Sprintf("/proxy/globaldatasources/%s%s", benchDatasource, path)
	case benchDashboardRoute:
		target = fmt.Sprintf("/proxy/projects/%s/dashboards/%s/datasources/%s%s", benchProject, benchDashboard, benchDatasource, path)
	case benchUnsavedRoute:
		// The UI sends the spec of the datasource being edited, with the method and the body of the query.
		unsavedSpec.Plugin.Spec = withBenchSecret(tb, unsavedSpec.Plugin.Spec)
		data, err := json.Marshal(unsavedProxyBody{Method: http.MethodPost, Body: []byte("query=up"), Spec: unsavedSpec})
		require.NoError(tb, err)
		method, target, body, contentType = http.MethodPost, fmt.Sprintf("/proxy/unsaved/projects/%s/datasources/api/v1/query", benchProject), string(data), "application/json"
	}

	return func() *http.Request {
		var reader io.Reader
		if len(body) > 0 {
			reader = strings.NewReader(body)
		}
		req := httptest.NewRequest(method, "http://perses.example.com"+target, reader)
		req.Header.Set("Accept", "application/json, text/plain, */*")
		req.Header.Set("Accept-Language", "en-US,en;q=0.9")
		req.Header.Set("User-Agent", "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36")
		if len(contentType) > 0 {
			req.Header.Set("Content-Type", contentType)
		}
		return req
	}
}

// withBenchSecret adds the secret to the proxy of a datasource plugin spec.
func withBenchSecret(tb testing.TB, pluginSpec any) any {
	tb.Helper()
	data, err := json.Marshal(pluginSpec)
	require.NoError(tb, err)
	var spec map[string]any
	require.NoError(tb, json.Unmarshal(data, &spec))
	proxySpec := spec["proxy"].(map[string]any)["spec"].(map[string]any)
	proxySpec["secret"] = benchSecretName
	return spec
}

func (b *proxyBench) serve() *benchResponseWriter {
	w := newBenchResponseWriter()
	b.e.ServeHTTP(w, b.newRequest())
	return w
}

func (b *proxyBench) serveOK(tb testing.TB) {
	if w := b.serve(); w.status != http.StatusOK {
		tb.Fatalf("unexpected status code %d", w.status)
	}
}

// BenchmarkProxy_serve measures a request to a datasource through the whole proxy: the route, the permission checks,
// the datasource lookup, the destination checks, the secret lookup and decryption, the transport, the allowed
// endpoints, the forwarding of the request and of the response.
//
// The fake datasource runs on the loopback interface, so the network cost is low, but sec/op still includes the round
// trip to the fake datasource and its own work: a regression of a few microseconds without allocation can stay within
// the noise, while B/op and allocs/op are precise. See the "Datasource proxy changes" section of CONTRIBUTING.md to
// compare two versions.
func BenchmarkProxy_serve(b *testing.B) {
	benchmarkProxyServe(b, benchCases)
}

func benchmarkProxyServe(b *testing.B, cases []benchCase) {
	for _, c := range cases {
		// The function of a sub-benchmark runs once per round with b.RunParallel, and the cleanups registered on the
		// sub-benchmark run after each round: the case is set up once here, and closed once it is measured.
		scope := &benchScope{TB: b}
		b.Cleanup(scope.close)
		bench := newProxyBench(scope, c)
		b.Run(c.name, func(b *testing.B) {
			b.ReportAllocs()
			if c.parallel {
				b.RunParallel(func(pb *testing.PB) {
					for pb.Next() {
						// b.Fatal must not be called from the goroutines of b.RunParallel.
						if w := bench.serve(); w.status != http.StatusOK {
							b.Errorf("unexpected status code %d", w.status)
							return
						}
					}
				})
				return
			}
			for b.Loop() {
				bench.serveOK(b)
			}
		})
		scope.close()
	}
}

// benchScope keeps the cleanups registered during the setup of a case, to run them when the case ends.
type benchScope struct {
	testing.TB
	cleanups []func()
}

func (s *benchScope) Cleanup(f func()) {
	s.cleanups = append(s.cleanups, f)
}

func (s *benchScope) close() {
	for i := len(s.cleanups) - 1; i >= 0; i-- {
		s.cleanups[i]()
	}
	s.cleanups = nil
}

// TestProxyBench_cases verifies that every case of BenchmarkProxy_serve goes through the whole proxy and reaches the
// datasource: a case measuring an error path (a denied destination, a missing permission, an unknown route...) would
// make the benchmark meaningless.
func TestProxyBench_cases(t *testing.T) {
	for _, c := range benchCases {
		t.Run(c.name, func(t *testing.T) {
			bench := newProxyBench(t, c)
			bench.datasource.keepRequests.Store(true)
			w := bench.serve()
			require.Equal(t, http.StatusOK, w.status)
			assert.Equal(t, c.wantPath(), bench.datasource.lastPath())
			assert.Equal(t, c.wantResponseSize(), w.written)
			switch c.auth() {
			case benchNoAuth:
				assert.Empty(t, bench.datasource.lastAuthorization())
			case benchBasicAuth:
				// The exact value proves the secret was decrypted with the right key: decrypting with a wrong key or
				// skipping the decryption still produces a Basic header, with a wrong password.
				wantAuthorization := "Basic " + base64.StdEncoding.EncodeToString([]byte("perses:a-password"))
				assert.Equal(t, wantAuthorization, bench.datasource.lastAuthorization())
			case benchSigV4Auth:
				// A valid signature proves the secret key was decrypted with the right key, and the body hashed.
				request, body := bench.datasource.lastRequest()
				require.NotNil(t, request)
				proxytest.RequireValidSigV4(t, request, body,
					aws.Credentials{AccessKeyID: benchSigV4AccessKey, SecretAccessKey: benchSigV4SecretKey}, benchSigV4Service, benchSigV4Region)
			}
		})
	}
}

// TestProxyBench_parallelReusesConnections verifies that the parallel case measures the proxy and not the opening of new
// connections: with more workers than idle connections kept by the transport, the extra connections would be closed
// after each response and opened again, exhausting the local ports on large machines.
func TestProxyBench_parallelReusesConnections(t *testing.T) {
	const workers = 16
	previous := runtime.GOMAXPROCS(workers)
	t.Cleanup(func() { runtime.GOMAXPROCS(previous) })

	bench := newProxyBench(t, benchCase{name: "parallel", route: benchProjectRoute, query: benchGetQuery, parallel: true})
	sendConcurrently := func(requests int) {
		var wg sync.WaitGroup
		for range workers {
			wg.Go(func() {
				for range requests {
					if w := bench.serve(); w.status != http.StatusOK {
						t.Errorf("unexpected status code %d", w.status)
						return
					}
				}
			})
		}
		wg.Wait()
	}
	// The first requests open the connections.
	sendConcurrently(10)
	opened := bench.datasource.newConnections.Load()
	sendConcurrently(100)
	// A connection can still be opened now and then, when a request starts before the connection of the previous
	// request is back in the pool, but not after every few responses.
	assert.Less(t, bench.datasource.newConnections.Load()-opened, int64(workers))
}

// TestProxyBench_idleConnectionsPerWorker verifies that the transport keeps an idle connection for each worker of the
// parallel case, also on the machines with more cores than the default limits of idle connections, per host and in
// total: the transport applies both limits.
func TestProxyBench_idleConnectionsPerWorker(t *testing.T) {
	const workers = config.DefaultHTTPProxyMaxIdleConns + 16
	previous := runtime.GOMAXPROCS(workers)
	t.Cleanup(func() { runtime.GOMAXPROCS(previous) })

	cfg := benchProxyConfig(t)
	assert.GreaterOrEqual(t, cfg.Proxy.HTTP.MaxIdleConnsPerHost, workers)
	assert.GreaterOrEqual(t, cfg.Proxy.HTTP.MaxIdleConns, workers)
}

// TestProxyBench_setupOncePerCase verifies that the setup of a case (crypto, resources, endpoint, fake datasource) is
// done once, outside the measured function: b.RunParallel calls the benchmark function once per round.
func TestProxyBench_setupOncePerCase(t *testing.T) {
	before := proxyBenchSetups.Load()
	testing.Benchmark(func(b *testing.B) {
		benchmarkProxyServe(b, []benchCase{{name: "parallel", route: benchProjectRoute, query: benchGetQuery, parallel: true}})
	})
	assert.Equal(t, int64(1), proxyBenchSetups.Load()-before)
}

// TestProxyBench_dashboardFixture verifies that the dashboard of the dashboard case is realistic: the proxy decodes the
// whole dashboard to find its datasource, so an empty dashboard would hide the cost of this decoding.
func TestProxyBench_dashboardFixture(t *testing.T) {
	var dashboardResource v1.Dashboard
	require.NoError(t, json.Unmarshal(benchDashboardJSON(t, "http://127.0.0.1:9090"), &dashboardResource))
	assert.Len(t, dashboardResource.Spec.Panels, benchDashboardPanels)
	require.Len(t, dashboardResource.Spec.Layouts, 1)
	assert.Contains(t, dashboardResource.Spec.Datasources, benchDatasource)
}

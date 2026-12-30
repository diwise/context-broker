package ngsild

import (
	"context"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/diwise/context-broker/internal/pkg/application/cim"
	"github.com/diwise/context-broker/pkg/ngsild"
	ngsitypes "github.com/diwise/context-broker/pkg/ngsild/types"
	"github.com/diwise/context-broker/pkg/ngsild/types/entities"
)

// Entities from a context source have their context in the body only as JSON-LD, so we always ask for that.
func TestAcceptHeader(t *testing.T) {
	const (
		contextLink = "<https://example.org/c.jsonld>; rel=\"http://www.w3.org/ns/json-ld#context\"; type=\"application/ld+json\""
		withContext = `{"@context":["https://example.org/c.jsonld"],"id":"i","location":{"type":"GeoProperty","value":{"type":"Point","coordinates":[17.1,62.2]}},"n":{"type":"Property","value":1.5},"type":"T"}`
		without     = `{"id":"i","location":{"type":"GeoProperty","value":{"type":"Point","coordinates":[17.1,62.2]}},"n":{"type":"Property","value":1.5},"type":"T"}`
		temporal    = `{"@context":["https://example.org/c.jsonld"],"id":"i","n":[{"type":"Property","value":1.5}],"type":"T"}`
	)
	is, ts, app := setupTest(t)
	defer ts.Close()

	var asked [][]string
	app.RetrieveEntityFunc = func(_ context.Context, _, _ string, h map[string][]string) (ngsitypes.Entity, error) {
		asked = append(asked, h["Accept"])
		return entities.NewFromJSON([]byte(withContext))
	}
	app.QueryEntitiesFunc = func(_ context.Context, _ string, _, _ []string, _ string, h map[string][]string) (*ngsild.QueryEntitiesResult, error) {
		asked = append(asked, h["Accept"])
		result := ngsild.NewQueryEntitiesResult()
		result.Count, result.Limit, result.PartialResult = 1, 1, true
		e, _ := entities.NewFromJSON([]byte(withContext))
		go func() { result.Found <- e; result.Found <- nil }()
		return result, nil
	}
	app.RetrieveTemporalEvolutionOfEntityFunc = func(_ context.Context, _, _ string, _ cim.TemporalQueryParams, h map[string][]string) (*ngsild.RetrieveTemporalEvolutionOfEntityResult, error) {
		asked = append(asked, h["Accept"])
		e, err := entities.NewTemporalFromJSON([]byte(temporal))
		return ngsild.NewRetrieveTemporalEvolutionOfEntityResult(e), err
	}
	app.QueryTemporalEvolutionOfEntitiesFunc = func(_ context.Context, _ string, _, _ []string, _ cim.TemporalQueryParams, h map[string][]string) (*ngsild.QueryTemporalEntitiesResult, error) {
		asked = append(asked, h["Accept"])
		result := ngsild.NewQueryTemporalEntitiesResult()
		e, _ := entities.NewTemporalFromJSON([]byte(temporal))
		go func() { result.Found <- e; result.Found <- nil }()
		return result, nil
	}

	const single, list, history, histories = "/ngsi-ld/v1/entities/i", "/ngsi-ld/v1/entities?type=T", "/ngsi-ld/v1/temporal/entities/i", "/ngsi-ld/v1/temporal/entities?type=T&timerel=after&timeAt=2026-01-01T00:00:00Z"
	bare := func(body string) string {
		return strings.Replace(body, `"@context":["https://example.org/c.jsonld"],`, "", 1)
	}
	for _, tc := range []struct{ accept, path, contentType, body string }{
		{ld_json, single, ld_json, withContext},
		{ld_json, list, ld_json, "[" + withContext + "]"},
		{ld_json, history, ld_json, temporal},
		{ld_json, histories, ld_json, "[" + temporal + "]"},
		{"", single, ld_json, withContext},
		{"*/*", single, ld_json, withContext},
		{"*/*", list, ld_json, "[" + withContext + "]"},
		{"*/*", history, ld_json, temporal},
		{"text/html,*/*;q=0.8", single, ld_json, withContext},
		{"application/json, application/ld+json;q=0.5", single, ld_json, withContext},
		{"application/json", single, "application/json", without},
		{"application/json;charset=utf-8", single, "application/json", without},
		{"application/json", list, "application/json", "[" + without + "]"},
		{"application/json", single + "?options=keyValues", "application/json", `{"id":"i","location":{"type":"Point","coordinates":[17.1,62.2]},"n":1.5,"type":"T"}`},
		{"application/json", history, "application/json", bare(temporal)},
		{"application/json", histories, "application/json", "[" + bare(temporal) + "]"},
		{geo_json, single, geo_json, ""},
		{geo_json, list, geo_json, ""},
	} {
		headers := [][]string{{"Accept", tc.accept}}
		if tc.accept == "" {
			headers = nil
		}
		resp, body := testRequest(is, ts, http.MethodGet, headers, tc.path, nil)
		if resp.StatusCode != http.StatusOK || resp.Header.Get("Content-Type") != tc.contentType || tc.body != "" && body != tc.body {
			t.Errorf("%q %s: %d %s\n got %s\nwant %s", tc.accept, tc.path, resp.StatusCode, resp.Header.Get("Content-Type"), body, tc.body)
		}
		if got := slices.Contains(resp.Header.Values("Link"), contextLink); got != (tc.contentType == "application/json") {
			t.Errorf("%q %s: Link = %q", tc.accept, tc.path, resp.Header.Values("Link"))
		}
		if strings.HasPrefix(tc.path, list) && !strings.Contains(strings.Join(resp.Header.Values("Link"), " "), `rel="next"`) {
			t.Errorf("%q %s: no next page", tc.accept, tc.path)
		}
		if tc.contentType == geo_json && !strings.Contains(body, `"coordinates":[17.1,62.2]`) {
			t.Errorf("%s: %s", tc.path, body)
		}
	}
	for _, accept := range asked {
		if !slices.Equal(accept, []string{ld_json}) {
			t.Errorf("asked the context source for %q", accept)
		}
	}

	// Without entities there is no context to refer to.
	app.QueryEntitiesFunc = nil
	is, empty, _ := setupTest(t)
	defer empty.Close()
	resp, body := testRequest(is, empty, http.MethodGet, acceptJSON, list, nil)
	if resp.StatusCode != http.StatusOK || body != "[]" || resp.Header.Get("Link") != "" {
		t.Errorf("no entities: %d %s %s", resp.StatusCode, body, resp.Header.Get("Link"))
	}
}

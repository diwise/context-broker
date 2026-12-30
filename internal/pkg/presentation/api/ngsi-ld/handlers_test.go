package ngsild

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/diwise/context-broker/internal/pkg/application/cim"
	"github.com/diwise/context-broker/pkg/datamodels/fiware"
	"github.com/diwise/context-broker/pkg/ngsild"
	"github.com/diwise/context-broker/pkg/ngsild/errors"
	ngsierrors "github.com/diwise/context-broker/pkg/ngsild/errors"
	ngsitypes "github.com/diwise/context-broker/pkg/ngsild/types"
	"github.com/diwise/context-broker/pkg/ngsild/types/entities"
	. "github.com/diwise/context-broker/pkg/ngsild/types/entities/decorators"
	"github.com/go-chi/chi/v5"
	"github.com/matryer/is"
)

const (
	ld_json  string = "application/ld+json"
	geo_json string = "application/geo+json"
)

var acceptJSONLD = [][]string{{"Accept", ld_json}}
var acceptJSON = [][]string{{"Accept", "application/json"}}
var jsonLDContent = [][]string{{"Content-Type", ld_json}}

func TestCreateEntity(t *testing.T) {
	is, ts, _ := setupTest(t)
	defer ts.Close()

	resp, _ := testRequest(is, ts, http.MethodPost, jsonLDContent, "/ngsi-ld/v1/entities", bytes.NewBuffer([]byte(entityJSON)))

	is.Equal(resp.StatusCode, http.StatusCreated) // Check status code
}

func TestCreateEntityWithWrongContentTypeReturnsUnsupportedMediaType(t *testing.T) {
	is, ts, _ := setupTest(t)
	defer ts.Close()

	req, _ := http.NewRequest("POST", ts.URL+"/ngsi-ld/v1/entities", bytes.NewBuffer([]byte(entityJSON)))
	req.Header.Add("Content-Type", "application/x-www-form-urlencoded")
	resp, err := http.DefaultClient.Do(req)
	is.NoErr(err) // http request failed
	defer resp.Body.Close()

	is.Equal(resp.StatusCode, http.StatusUnsupportedMediaType) // Check status code
}

func TestCreateEntityWithBadDataReturnsInvalidRequest(t *testing.T) {
	is, ts, _ := setupTest(t)
	defer ts.Close()

	resp, _ := testRequest(is, ts, http.MethodPost, jsonLDContent, "/ngsi-ld/v1/entities", bytes.NewBuffer([]byte("this is not my json")))

	is.Equal(resp.StatusCode, http.StatusBadRequest) // Check status code
}

func TestCreateEntityCanHandleAlreadyExistsError(t *testing.T) {
	is, ts, app := setupTest(t)
	defer ts.Close()

	app.CreateEntityFunc = func(context.Context, string, ngsitypes.Entity, map[string][]string) (*ngsild.CreateEntityResult, error) {
		return nil, errors.NewAlreadyExistsError("already exists")
	}

	resp, _ := testRequest(is, ts, http.MethodPost, jsonLDContent, "/ngsi-ld/v1/entities", bytes.NewBuffer([]byte(entityJSON)))

	is.Equal(resp.StatusCode, http.StatusConflict) // Check status code
}

func TestCreateEntityCanHandleInternalError(t *testing.T) {
	is, ts, app := setupTest(t)
	defer ts.Close()

	app.CreateEntityFunc = func(context.Context, string, ngsitypes.Entity, map[string][]string) (*ngsild.CreateEntityResult, error) {
		return nil, fmt.Errorf("some unknown error")
	}

	resp, _ := testRequest(is, ts, http.MethodPost, jsonLDContent, "/ngsi-ld/v1/entities", bytes.NewBuffer([]byte(entityJSON)))

	is.Equal(resp.StatusCode, http.StatusInternalServerError) // Check status code
}

func TestDeleteEntityWithoutTokenReturns401(t *testing.T) {
	is, ts, _ := setupTest(t)
	defer ts.Close()

	resp, _ := testRequest(is, ts, http.MethodDelete, acceptJSON, "/ngsi-ld/v1/entities/id-of-entity-to-be-deleted", nil)

	is.Equal(resp.StatusCode, http.StatusUnauthorized)
}

func TestQueryEntitiesWithNoTypesOrAttrsReturnsBadRequest(t *testing.T) {
	is, ts, _ := setupTest(t)
	defer ts.Close()

	resp, _ := testRequest(is, ts, http.MethodGet, acceptJSONLD, "/ngsi-ld/v1/entities", nil)

	is.Equal(resp.StatusCode, http.StatusBadRequest) // Check status code
}

func TestQueryEntitiesForwardsSingleType(t *testing.T) {
	is, ts, app := setupTest(t)
	defer ts.Close()

	_, _ = testRequest(is, ts, http.MethodGet, acceptJSONLD, "/ngsi-ld/v1/entities?type=A", nil)

	is.Equal(len(app.QueryEntitiesCalls()), 1)
	is.Equal(len(app.QueryEntitiesCalls()[0].EntityTypes), 1)
	is.Equal(app.QueryEntitiesCalls()[0].EntityTypes[0], "A")
}

func TestQueryEntitiesForwardsMultipleTypes(t *testing.T) {
	is, ts, app := setupTest(t)
	defer ts.Close()

	_, _ = testRequest(is, ts, http.MethodGet, acceptJSONLD, "/ngsi-ld/v1/entities?type=A,B,C", nil)

	is.Equal(len(app.QueryEntitiesCalls()), 1)
	is.Equal(len(app.QueryEntitiesCalls()[0].EntityTypes), 3)
	is.Equal(app.QueryEntitiesCalls()[0].EntityTypes[2], "C")
}

func TestQueryEntitiesForwardsCorrectPathAndQuery(t *testing.T) {
	is, ts, app := setupTest(t)
	defer ts.Close()

	pathAndQuery := "/ngsi-ld/v1/entities?type=A,B,C"
	_, _ = testRequest(is, ts, http.MethodGet, acceptJSONLD, pathAndQuery, nil)

	is.Equal(len(app.QueryEntitiesCalls()), 1)
	is.Equal(app.QueryEntitiesCalls()[0].Query, pathAndQuery)
}

func TestQueryEntities(t *testing.T) {
	is, ts, app := setupTest(t)
	defer ts.Close()

	app.QueryEntitiesFunc = func(ctx context.Context, tenant string, types []string, attrs []string, q string, h map[string][]string) (*ngsild.QueryEntitiesResult, error) {
		qer := ngsild.NewQueryEntitiesResult()
		go func() {
			e, _ := fiware.NewWeatherObserved(
				"Spain-WeatherObserved-Valladolid-2016-11-30T07:00:00.00Z",
				41.640833333, -4.754444444,
				"2016-11-30T07:00:00.00Z",
				Temperature(3.3),
			)
			qer.Found <- e
			qer.Found <- nil
		}()
		return qer, nil
	}

	_, _ = testRequest(is, ts, http.MethodGet, acceptJSONLD, "/ngsi-ld/v1/entities?type=A", nil)

	is.Equal(len(app.QueryEntitiesCalls()), 1)
	//is.Equal(responseBody, "test")
}

func TestQueryEntitiesAsGeoJSON(t *testing.T) {
	is, ts, app := setupTest(t)
	defer ts.Close()

	app.QueryEntitiesFunc = func(ctx context.Context, tenant string, types []string, attrs []string, q string, h map[string][]string) (*ngsild.QueryEntitiesResult, error) {
		qer := ngsild.NewQueryEntitiesResult()
		go func() {
			e, _ := fiware.NewWeatherObserved(
				"Spain-WeatherObserved-Valladolid-2016-11-30T07:00:00.00Z",
				41.640833333, -4.754444444,
				"2016-11-30T07:00:00.00Z",
				Temperature(3.3),
			)
			qer.Found <- e
			qer.Found <- nil
		}()
		return qer, nil
	}

	_, responseBody := testRequest(is, ts, http.MethodGet, [][]string{{"Accept", geo_json}}, "/ngsi-ld/v1/entities?type=A", nil)

	is.Equal(responseBody, weatherObservedGeoJson)
}

func TestRetrieveTypes(t *testing.T) {
	is, ts, app := setupTest(t)
	defer ts.Close()

	app.RetrieveTypesFunc = func(ctx context.Context, tenant string, headers map[string][]string) ([]string, error) {
		return []string{"Beach", "Device"}, nil
	}

	resp, responseBody := testRequest(is, ts, http.MethodGet, acceptJSONLD, "/ngsi-ld/v1/types", nil)

	const expectation string = `{"@context":["https://raw.githubusercontent.com/diwise/context-broker/main/assets/jsonldcontexts/default-context.jsonld"],"id":"entity-type-list-default","type":"EntityTypeList","typeList":{"type":"Property","value":["Beach","Device"]}}`
	is.Equal(resp.StatusCode, http.StatusOK) // Check status code
	is.Equal(responseBody, expectation)
}

func TestUpdateEntityAttributes(t *testing.T) {
	is, ts, app := setupTest(t)
	defer ts.Close()

	app.UpdateEntityAttributesFunc = func(ctx context.Context, tenant, entityID string, fragment ngsitypes.EntityFragment, h map[string][]string) (*ngsild.UpdateEntityAttributesResult, error) {
		return &ngsild.UpdateEntityAttributesResult{
			Updated: []string{entityID},
		}, nil
	}

	fragment, err := entities.NewFragment(Status("off"))
	is.NoErr(err)

	body, err := fragment.MarshalJSON()
	is.NoErr(err)

	resp, _ := testRequest(is, ts, http.MethodPatch, jsonLDContent, "/ngsi-ld/v1/entities/idtobepatched/attrs/", bytes.NewBuffer(body))

	is.Equal(resp.StatusCode, http.StatusNoContent) // should return 204 No Content
}

func TestUpdateEntityAttributesWithPropertyMetadata(t *testing.T) {
	is, ts, app := setupTest(t)
	defer ts.Close()

	app.UpdateEntityAttributesFunc = func(ctx context.Context, tenant, entityID string, fragment ngsitypes.EntityFragment, h map[string][]string) (*ngsild.UpdateEntityAttributesResult, error) {
		const expectedFragmentJSON string = `{"@context":["https://raw.githubusercontent.com/diwise/context-broker/main/assets/jsonldcontexts/default-context.jsonld"],"waterConsumption":{"type":"Property","value":100,"observedAt":"2006-01-02T15:04:05Z","observedBy":{"type":"Relationship","object":"some_device"},"unitCode":"LTR"}}`

		reqb, err := json.Marshal(fragment)
		is.NoErr(err)
		is.Equal(string(reqb), expectedFragmentJSON)

		return &ngsild.UpdateEntityAttributesResult{
			Updated: []string{entityID},
		}, nil
	}

	body := []byte("{\"@context\":[\"https://raw.githubusercontent.com/diwise/context-broker/main/assets/jsonldcontexts/default-context.jsonld\"],\"waterConsumption\":{\"type\":\"Property\",\"value\":100,\"observedAt\":\"2006-01-02T15:04:05Z\",\"observedBy\":{\"type\":\"Relationship\",\"object\":\"some_device\"},\"unitCode\":\"LTR\"}}")

	resp, _ := testRequest(is, ts, http.MethodPatch, jsonLDContent, "/ngsi-ld/v1/entities/idtobepatched/attrs/", bytes.NewBuffer(body))

	is.Equal(resp.StatusCode, http.StatusNoContent) // should return 204 No Content
}

func TestUpdateEntityAttribute(t *testing.T) {
	is, ts, app := setupTest(t)
	defer ts.Close()

	const path, attribute = "/ngsi-ld/v1/entities/urn:ngsi-ld:Device:1/attrs/temperature", `{"@context":["https://example.org/c.jsonld"],"type":"Property","value":7}`

	app.UpdateEntityAttributeFunc = func(ctx context.Context, tenant, entityID, attributeName string, fragment ngsitypes.EntityFragment, h map[string][]string) (*ngsild.UpdateEntityAttributesResult, error) {
		body, err := json.Marshal(fragment)
		is.NoErr(err)
		is.Equal(entityID, "urn:ngsi-ld:Device:1")
		is.Equal(attributeName, "temperature")
		is.Equal(string(body), `{"@context":["https://example.org/c.jsonld"],"temperature":{"type":"Property","value":7}}`)
		return &ngsild.UpdateEntityAttributesResult{}, nil
	}

	resp, _ := testRequest(is, ts, http.MethodPatch, jsonLDContent, path, strings.NewReader(attribute))
	is.Equal(resp.StatusCode, http.StatusNoContent)

	for _, body := range []string{"{", `"text"`, `{"type":"Property","value":7}`} {
		resp, _ = testRequest(is, ts, http.MethodPatch, jsonLDContent, path, strings.NewReader(body))
		is.Equal(resp.StatusCode, http.StatusBadRequest) // the payload can not be decoded
	}

	app.UpdateEntityAttributeFunc = func(context.Context, string, string, string, ngsitypes.EntityFragment, map[string][]string) (*ngsild.UpdateEntityAttributesResult, error) {
		return nil, ngsierrors.NewNotFoundError("no such attribute")
	}

	resp, _ = testRequest(is, ts, http.MethodPatch, jsonLDContent, path, strings.NewReader(attribute))
	is.Equal(resp.StatusCode, http.StatusNotFound)
}

func TestAppendEntityAttributes(t *testing.T) {
	is, ts, app := setupTest(t)
	defer ts.Close()

	const path, attributes = "/ngsi-ld/v1/entities/urn:ngsi-ld:Device:1/attrs", `{"@context":["https://example.org/c.jsonld"],"temperature":{"type":"Property","value":7}}`

	app.AppendEntityAttributesFunc = func(ctx context.Context, tenant, entityID string, fragment ngsitypes.EntityFragment, overwrite bool, h map[string][]string) (*ngsild.UpdateEntityAttributesResult, error) {
		body, err := json.Marshal(fragment)
		is.NoErr(err)
		is.Equal(entityID, "urn:ngsi-ld:Device:1")
		is.Equal(string(body), attributes)
		return &ngsild.UpdateEntityAttributesResult{}, nil
	}

	for _, suffix := range []string{"", "/"} {
		resp, _ := testRequest(is, ts, http.MethodPost, jsonLDContent, path+suffix, strings.NewReader(attributes))
		is.Equal(resp.StatusCode, http.StatusNoContent)
	}
	is.Equal(len(app.AppendEntityAttributesCalls()), 2)

	resp, _ := testRequest(is, ts, http.MethodPost, jsonLDContent, path+"?options=noOverwrite", strings.NewReader(attributes))
	is.Equal(resp.StatusCode, http.StatusNoContent)

	resp, _ = testRequest(is, ts, http.MethodPost, jsonLDContent, path+"?options=unknown", strings.NewReader(attributes))
	is.Equal(resp.StatusCode, http.StatusBadRequest)

	calls := app.AppendEntityAttributesCalls()
	is.Equal(len(calls), 3)
	is.True(calls[0].Overwrite)
	is.True(!calls[2].Overwrite)

	app.AppendEntityAttributesFunc = func(context.Context, string, string, ngsitypes.EntityFragment, bool, map[string][]string) (*ngsild.UpdateEntityAttributesResult, error) {
		return ngsild.NewUpdateEntityAttributesResult([]byte(`{"updated":[],"notUpdated":[{"title":"Bad Input","attributes":["temperature"]}]}`))
	}

	resp, body := testRequest(is, ts, http.MethodPost, jsonLDContent, path, strings.NewReader(attributes))
	is.Equal(resp.StatusCode, http.StatusMultiStatus)
	is.Equal(body, `{"updated":[],"notUpdated":[{"attributeName":"temperature","reason":"Bad Input"}]}`)
}

func TestRequestDefaultContext(t *testing.T) {
	is, ts, _ := setupTest(t)
	defer ts.Close()

	resp, _ := testRequest(is, ts, http.MethodGet, acceptJSON, "/ngsi-ld/v1/jsonldContexts/default-context.jsonld", nil)

	is.Equal(resp.StatusCode, http.StatusOK)
}

func TestRequestCoreContext(t *testing.T) {
	is, ts, _ := setupTest(t)
	defer ts.Close()

	// Mintaka asks for the context as plain text
	resp, body := testRequest(is, ts, http.MethodGet, [][]string{{"Accept", "text/plain"}}, "/ngsi-ld/v1/jsonldContexts/ngsi-ld-core-context-v1.6.jsonld", nil)

	is.Equal(resp.StatusCode, http.StatusOK)

	contents := struct {
		Context map[string]any `json:"@context"`
	}{}
	is.NoErr(json.Unmarshal([]byte(body), &contents))
	is.Equal(contents.Context["ngsi-ld"], "https://uri.etsi.org/ngsi-ld/")
}

func TestRequestUnknownContextFailsWith404(t *testing.T) {
	is, ts, _ := setupTest(t)
	defer ts.Close()

	resp, _ := testRequest(is, ts, http.MethodGet, acceptJSON, "/ngsi-ld/v1/jsonldContexts/unknown-context.jsonld", nil)

	is.Equal(resp.StatusCode, http.StatusNotFound)
}

func testRequest(is *is.I, ts *httptest.Server, method string, headers [][]string, path string, body io.Reader) (*http.Response, string) {
	req, err := http.NewRequest(method, ts.URL+path, body)
	is.NoErr(err)

	for _, hdr := range headers {
		req.Header.Add(hdr[0], hdr[1])
	}

	resp, err := http.DefaultClient.Do(req)
	is.NoErr(err) // http request failed
	defer resp.Body.Close()

	respBody, err := io.ReadAll(resp.Body)
	is.NoErr(err) // failed to read response body

	return resp, string(respBody)
}

func setupTest(t *testing.T) (*is.I, *httptest.Server, *cim.ContextInformationManagerMock) {
	is := is.New(t)
	r := chi.NewRouter()
	ts := httptest.NewServer(r)

	app := &cim.ContextInformationManagerMock{
		CreateEntityFunc: func(ctx context.Context, tenant string, entity ngsitypes.Entity, h map[string][]string) (*ngsild.CreateEntityResult, error) {
			return ngsild.NewCreateEntityResult("somewhere"), nil
		},
		QueryEntitiesFunc: func(ctx context.Context, tenant string, types []string, attrs []string, q string, h map[string][]string) (*ngsild.QueryEntitiesResult, error) {
			qer := ngsild.NewQueryEntitiesResult()
			go func() { qer.Found <- nil }()
			return qer, nil
		},
	}

	policies := bytes.NewBufferString(opaModule)
	RegisterHandlers(context.Background(), r, policies, app)

	return is, ts, app
}

var entityJSON string = `{
    "id": "urn:ngsi-ld:Device:testdevice",
    "type": "Device",
    "@context": [
        "https://schema.lab.fiware.org/ld/context",
        "https://uri.etsi.org/ngsi-ld/v1/ngsi-ld-core-context.jsonld"
    ]
}`

var weatherObservedGeoJson string = `{"type":"FeatureCollection","features":[{"id":"urn:ngsi-ld:WeatherObserved:Spain-WeatherObserved-Valladolid-2016-11-30T07:00:00.00Z","type":"Feature","geometry":{"type":"Point","coordinates":[-4.754444444,41.640833333]},"properties":{"dateObserved":{"type":"Property","value":{"@type":"DateTime","@value":"2016-11-30T07:00:00.00Z"}},"location":{"type":"GeoProperty","value":{"type":"Point","coordinates":[-4.754444444,41.640833333]}},"temperature":{"type":"Property","value":3.3},"type":"WeatherObserved"}}],"@context":["https://schema.lab.fiware.org/ld/context","https://uri.etsi.org/ngsi-ld/v1/ngsi-ld-core-context.jsonld"]}`

const opaModule string = `
#
# Use https://play.openpolicyagent.org for easier editing/validation of this policy file
#

package example.authz

default allow := false

allow = response {
    not input.method == "DELETE"

    response := {
    }
}
`

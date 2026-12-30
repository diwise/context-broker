package contextbroker

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/diwise/context-broker/internal/pkg/application/cim"
	cfg "github.com/diwise/context-broker/internal/pkg/application/config"
	ngsierrors "github.com/diwise/context-broker/pkg/ngsild/errors"
	"github.com/diwise/context-broker/pkg/ngsild/types"
	"github.com/diwise/context-broker/pkg/ngsild/types/entities"
	testutils "github.com/diwise/service-chassis/pkg/test/http"
	"github.com/diwise/service-chassis/pkg/test/http/expects"
	"github.com/diwise/service-chassis/pkg/test/http/response"
	"github.com/matryer/is"
)

func TestNewWithEmptyConfig(t *testing.T) {
	is := is.New(t)

	_, err := New(context.Background(), withEmptyConfig())

	is.NoErr(err)
}

func TestNewWithDefaultConfig(t *testing.T) {
	is := is.New(t)

	_, err := New(context.Background(), withDefaultTestConfig("", ""))
	is.NoErr(err)
}

func TestThatCreateEntityWithUnknownTenantFails(t *testing.T) {
	is := is.New(t)

	broker, err := New(context.Background(), withDefaultTestConfig("", ""))
	is.NoErr(err)

	_, err = broker.CreateEntity(context.Background(), "unknown", testEntity("", ""), nil)

	is.True(err != nil) // should have returned an error
}

func TestThatCreateEntityWithUnknownEntityTypeFails(t *testing.T) {
	is := is.New(t)

	broker, err := New(context.Background(), withDefaultTestConfig("", ""))
	is.NoErr(err)

	_, err = broker.CreateEntity(context.Background(), "testtenant", testEntity("Unknown", "id"), nil)
	is.True(err != nil) // should have returned an error
}

func TestThatCreateEntityWithMismatchingIDFails(t *testing.T) {
	is := is.New(t)

	broker, err := New(context.Background(), withDefaultTestConfig("", ""))
	is.NoErr(err)

	_, err = broker.CreateEntity(context.Background(), "testtenant", testEntity("Device", "badid"), nil)
	is.True(err != nil) // should have returned an error
}

func TestThatRetrieveTypesWorks(t *testing.T) {
	is := is.New(t)

	broker, err := New(context.Background(), withDefaultTestConfig("", ""))
	is.NoErr(err)

	availableTypes, err := broker.RetrieveTypes(context.Background(), "testtenant", nil)
	is.NoErr(err)

	is.Equal(availableTypes, []string{"Device", "DeviceModel"})
}

var Expects = testutils.Expects
var Returns = testutils.Returns
var anyInput = expects.AnyInput

func TestThatCreateEntityWithMatchingTypeAndIDWorks(t *testing.T) {
	is := is.New(t)

	s := testutils.NewMockServiceThat(
		Expects(is, anyInput()),
		Returns(
			response.ContentType("application/ld+json"),
			response.Location("testlocation"),
			response.Code(http.StatusCreated),
		),
	)
	defer s.Close()

	broker, err := New(context.Background(), withDefaultTestConfig(s.URL(), ""))
	is.NoErr(err)

	_, err = broker.CreateEntity(context.Background(), "testtenant", testEntity("Device", "urn:ngsi-ld:Device:testid"), nil)
	is.NoErr(err) // should not return an error
}

func TestThatNotificationsAreSent_ThisTestShouldBeBrokenUp(t *testing.T) {
	is := is.New(t)

	s := testutils.NewMockServiceThat(
		Expects(is, anyInput()),
		Returns(
			response.ContentType("application/ld+json"),
			response.Location("testlocation"),
			response.Code(http.StatusCreated),
		),
	)
	defer s.Close()

	ns := testutils.NewMockServiceThat(Expects(is, anyInput()), Returns(response.Code(http.StatusOK)))
	defer ns.Close()

	broker, err := New(context.Background(), withDefaultTestConfig(s.URL(), ns.URL()))
	is.NoErr(err)

	broker.Start()

	_, err = broker.CreateEntity(context.Background(), "testtenant", testEntity("Device", "urn:ngsi-ld:Device:testid"), nil)
	is.NoErr(err) // should not return an error

	broker.Stop()

	is.Equal(ns.RequestCount(), 1)
}

func withDefaultTestConfig(brokerEndpoint, notificationEndpoint string) cfg.Config {
	cfg := cfg.Config{
		Tenants: []cfg.Tenant{
			{
				ID: "testtenant",
				ContextSources: []cfg.ContextSourceConfig{
					{
						Endpoint: brokerEndpoint,
						Information: []cfg.RegistrationInfo{
							{
								Entities: []cfg.EntityInfo{
									{
										IDPattern: "^urn:ngsi-ld:Device:.+",
										Type:      "Device",
									},
								},
							},
							{
								Entities: []cfg.EntityInfo{
									{
										IDPattern: "^urn:ngsi-ld:DeviceModel:.+",
										Type:      "DeviceModel",
									},
								},
							},
						},
					},
				},
				Notifications: []cfg.Notification{
					{
						Endpoint: notificationEndpoint,
					},
				},
			},
		},
	}

	return cfg
}

func withEmptyConfig() cfg.Config {
	return cfg.Config{}
}

func testEntity(entityType, entityID string) types.Entity {
	e, _ := entities.New(entityID, entityType)
	return e
}

const storedEntity string = `{"@context":"` + entities.DefaultContextURL + `","id":"urn:ngsi-ld:Device:1","type":"Device",
	"bare":{"type":"Property","value":1},"bareText":{"type":"Property","value":"a"},"bareList":{"type":"Property","value":["a"]},
	"timed":{"type":"Property","value":1,"observedAt":"2026-12-30T10:00:00Z"},
	"timedList":{"type":"Property","value":[1,2],"observedAt":"2026-12-30T10:00:00Z"},
	"bareBool":{"type":"Property","value":true},"timedBool":{"type":"Property","value":true,"observedAt":"2026-12-30T10:00:00Z"},
	"unit":{"type":"Property","value":1,"unitCode":"CEL"},
	"bareObject":{"type":"Property","value":{"a":1}},
	"object":{"type":"Property","value":{"a":1,"b":{"c":1,"d":2},"at":{"@type":"DateTime","@value":"2026-12-30T10:00:00Z"}},"observedAt":"2026-12-30T10:00:00Z"},
	"escaped":{"type":"Property","value":{"a":"\\\"","at":{"@type":"DateTime","@value":"2026-12-30T10:00:00Z"},"b":{"c":1,"d":2}},"observedAt":"2026-12-30T10:00:00Z"},
	"time":{"type":"Property","value":{"@type":"DateTime","@value":"2026-12-30T10:00:00Z"}},
	"nestedList":{"type":"Property","value":[{"a":{"b":1}}]},
	"friend":{"type":"Relationship","object":"urn:ngsi-ld:Device:2"}}`

type call struct{ request, body string }

// contextSource answers as Orion-LD and keeps all requests except those that read the entity.
type contextSource struct {
	*httptest.Server
	mu    sync.Mutex
	calls []call
	links []string // The Link header of each request that reads the entity.
	fail  string   // The path of a request that fails.
}

func newContextSource(t *testing.T) *contextSource {
	s := &contextSource{}
	s.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.mu.Lock()
		defer s.mu.Unlock()
		if r.Method == http.MethodGet {
			s.links = append(s.links, r.Header.Get("Link"))
			_, _ = w.Write([]byte(storedEntity))
			return
		}
		body, _ := io.ReadAll(r.Body)
		request := r.Method + " " + r.URL.Path
		if r.URL.RawQuery != "" {
			request += "?" + r.URL.RawQuery
		}
		s.calls = append(s.calls, call{request, string(body)})
		if r.Method == http.MethodPost && strings.Contains(string(body), "https://example.org/timed") {
			w.WriteHeader(http.StatusMultiStatus)
			_, _ = w.Write([]byte(`{"updated":["added"],"notUpdated":[{"statusCode":400,"title":"attribute already exists","attributes":["timed"]}]}`))
			return
		}
		if s.fail != "" && strings.HasSuffix(r.URL.Path, s.fail) {
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{"type":"https://uri.etsi.org/ngsi-ld/errors/BadRequestData","title":"t","detail":"refused"}`))
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	t.Cleanup(s.Close)
	return s
}

func fragment(t *testing.T, attributes string) types.EntityFragment {
	t.Helper()
	f, err := entities.NewFragmentFromJSON([]byte(`{"@context":["` + entities.DefaultContextURL + `"]` + attributes + `}`))
	if err != nil {
		t.Fatal(err)
	}
	return f
}

// Orion-LD 1.5.1 crashes when an attribute without metadata gets some in a merge, and does not store any history of a merge
// that adds an attribute or metadata. It also crashes when an append has a type in the body.
func TestMergeEntityAvoidsRequestsThatOrionCannotHandle(t *testing.T) {
	const (
		entity  = "/ngsi-ld/v1/entities/urn:ngsi-ld:Device:1"
		context = `{"@context":["` + entities.DefaultContextURL + `"]`
		at      = `"observedAt":"2026-12-30T11:00:00Z"`
	)
	for name, tc := range map[string]struct {
		attributes string
		want       []call
	}{
		"nothing": {``, []call{{"PATCH " + entity, context + `}`}}},
		"unchanged": {`,"timed":{"type":"Property","value":1,"observedAt":"2026-12-30T10:00:00Z"}`,
			[]call{{"PATCH " + entity, context + `}`}}},
		"unchanged boolean": {`,"timedBool":{"type":"Property","value":true,"observedAt":"2026-12-30T10:00:00Z"}`,
			[]call{{"PATCH " + entity, context + `}`}}},
		"new boolean at the same time": {`,"timedBool":{"type":"Property","value":false,"observedAt":"2026-12-30T10:00:00Z"}`,
			[]call{{"PATCH " + entity, context + `,"timedBool":{"type":"Property","value":false,"observedAt":"2026-12-30T10:00:00Z"}}`}}},
		"time to a boolean": {`,"bareBool":{"type":"Property","value":true,` + at + `}`,
			[]call{{"PATCH " + entity + "/attrs/bareBool", context + `,` + at + `,"type":"Property","value":true}`}}},
		"observedBy to a boolean": {`,"timedBool":{"type":"Property","value":true,` + at + `,"observedBy":{"type":"Relationship","object":"urn:x"}}`,
			[]call{{"PATCH " + entity + "/attrs/timedBool", context + `,` + at + `,"observedBy":{"type":"Relationship","object":"urn:x"},"type":"Property","value":true}`}}},
		"time to a list": {`,"bareList":{"type":"Property","value":["a"],` + at + `}`,
			[]call{{"PATCH " + entity + "/attrs/bareList", context + `,` + at + `,"type":"Property","value":["a"]}`}}},
		"unit to a list with a time": {`,"timedList":{"type":"Property","value":[1,2],` + at + `,"unitCode":"CEL"}`,
			[]call{{"PATCH " + entity + "/attrs/timedList", context + `,` + at + `,"type":"Property","unitCode":"CEL","value":[1,2]}`}}},
		"new values and time to a list": {`,"timedList":{"type":"Property","value":[2,true],` + at + `}`,
			[]call{{"PATCH " + entity, context + `,"timedList":{"type":"Property","value":[2,true],` + at + `}}`}}},
		"a text that becomes a boolean": {`,"bareText":{"type":"Property","value":true,` + at + `}`,
			[]call{{"PATCH " + entity + "/attrs/bareText", context + `,` + at + `,"type":"Property","value":true}`}}},
		"new value and time": {`,"timed":{"type":"Property","value":2,` + at + `}`,
			[]call{{"PATCH " + entity, context + `,"timed":{"type":"Property","value":2,` + at + `}}`}}},
		"new value without metadata": {`,"bare":{"type":"Property","value":2},"friend":{"type":"Relationship","object":"urn:x"}`,
			[]call{{"PATCH " + entity, context + `,"bare":{"type":"Property","value":2},"friend":{"type":"Relationship","object":"urn:x"}}`}}},
		"time to an attribute with a unit": {`,"unit":{"type":"Property","value":2,` + at + `}`,
			[]call{{"PATCH " + entity + "/attrs/unit", context + `,` + at + `,"type":"Property","value":2}`}}},
		"new value to an attribute with a unit": {`,"unit":{"type":"Property","value":2}`,
			[]call{{"PATCH " + entity, context + `,"unit":{"type":"Property","value":2}}`}}},
		"unit to an attribute with a time": {`,"timed":{"type":"Property","value":2,"unitCode":"CEL",` + at + `}`,
			[]call{{"PATCH " + entity + "/attrs/timed", context + `,` + at + `,"type":"Property","unitCode":"CEL","value":2}`}}},
		"time to a number": {`,"bare":{"type":"Property","value":1,` + at + `}`,
			[]call{{"PATCH " + entity + "/attrs/bare", context + `,` + at + `,"type":"Property","value":1}`}}},
		"unit to a number": {`,"bare":{"type":"Property","value":1,"unitCode":"CEL"}`,
			[]call{{"PATCH " + entity + "/attrs/bare", context + `,"type":"Property","unitCode":"CEL","value":1}`}}},
		"observedBy to a number": {`,"bare":{"type":"Property","value":1,"observedBy":{"type":"Relationship","object":"urn:x"}}`,
			[]call{{"PATCH " + entity + "/attrs/bare", context + `,"observedBy":{"type":"Relationship","object":"urn:x"},"type":"Property","value":1}`}}},
		"time to a text": {`,"bareText":{"type":"Property","value":"b",` + at + `}`,
			[]call{{"PATCH " + entity + "/attrs/bareText", context + `,` + at + `,"type":"Property","value":"b"}`}}},
		"time to a list that becomes a number": {`,"bareList":{"type":"Property","value":2,` + at + `}`,
			[]call{{"PATCH " + entity + "/attrs/bareList", context + `,` + at + `,"type":"Property","value":2}`}}},
		"new keys to an object": {`,"object":{"type":"Property","value":{"a":2,"e":{"f":1,"g":null}},` + at + `}`,
			[]call{{"PATCH " + entity, context + `,"object":{"type":"Property","value":{"a":2,"e":{"f":1}},` + at + `}}`}}},
		"null to an object": {`,"object":{"type":"Property","value":{"a":null,"b":"urn:ngsi-ld:null"},` + at + `}`,
			[]call{{"PATCH " + entity, context + `,"object":{"type":"Property","value":{"a":null,"b":"urn:ngsi-ld:null"},` + at + `}}`}}},
		"a change inside an object": {`,"object":{"type":"Property","value":{"b":{"d":null,"e":3}},` + at + `}`,
			[]call{{"PATCH " + entity + "/attrs/object", context + `,` + at + `,"type":"Property","value":{"a":1,"at":{"@type":"DateTime","@value":"2026-12-30T10:00:00Z"},"b":{"c":1,"e":3}}}`}}},
		"a change inside an object with a backslash": {`,"escaped":{"type":"Property","value":{"b":{"d":3}},` + at + `}`,
			[]call{{"PATCH " + entity, context + `,"escaped":{"type":"Property","value":{"b":{"d":3}},` + at + `}}`}}},
		"a key with a dot": {`,"escaped":{"type":"Property","value":{"c.d":3},` + at + `}`,
			[]call{{"PATCH " + entity + "/attrs/escaped", context + `,` + at + `,"type":"Property","value":{"a":"\\\"","at":{"@type":"DateTime","@value":"2026-12-30T10:00:00Z"},"b":{"c":1,"d":2},"c.d":3}}`}}},
		"an object instead of a time in an object": {`,"object":{"type":"Property","value":{"at":{"a":1}},` + at + `}`,
			[]call{{"PATCH " + entity + "/attrs/object", context + `,` + at + `,"type":"Property","value":{"a":1,"at":{"a":1},"b":{"c":1,"d":2}}}`}}},
		"an object instead of a time, with a backslash": {`,"escaped":{"type":"Property","value":{"at":{"a":1}},` + at + `}`,
			[]call{{"PATCH " + entity + "/attrs/escaped", context + `,` + at + `,"type":"Property","value":{"a":"\\\"","at":{"a":1},"b":{"c":1,"d":2}}}`}}},
		"time to an object": {`,"bareObject":{"type":"Property","value":{"b":2},` + at + `}`,
			[]call{{"PATCH " + entity + "/attrs/bareObject", context + `,` + at + `,"type":"Property","value":{"a":1,"b":2}}`}}},
		"unit and observedBy to an object": {`,"object":{"type":"Property","value":{"b":2},` + at + `,"unitCode":"CEL","observedBy":{"type":"Relationship","object":"urn:x"}}`,
			[]call{{"PATCH " + entity + "/attrs/object", context + `,` + at + `,"observedBy":{"type":"Relationship","object":"urn:x"},"type":"Property","unitCode":"CEL","value":{"a":1,"at":{"@type":"DateTime","@value":"2026-12-30T10:00:00Z"},"b":2}}`}}},
		"an object that becomes a time": {`,"bareObject":{"type":"Property","value":{"@type":"DateTime","@value":"2026-12-30T11:00:00Z"}}`,
			[]call{{"PATCH " + entity + "/attrs/bareObject", context + `,"type":"Property","value":{"@type":"DateTime","@value":"2026-12-30T11:00:00Z"}}`}}},
		"a time that becomes an object": {`,"time":{"type":"Property","value":{"a":1,"b":null}}`,
			[]call{{"PATCH " + entity + "/attrs/time", context + `,"type":"Property","value":{"a":1}}`}}},
		"a new time": {`,"time":{"type":"Property","value":{"@type":"DateTime","@value":"2026-12-30T11:00:00Z"}}`,
			[]call{{"PATCH " + entity, context + `,"time":{"type":"Property","value":{"@type":"DateTime","@value":"2026-12-30T11:00:00Z"}}}`}}},
		"a list with one object to an object": {`,"bareObject":{"type":"Property","value":[{"b":2}]}`,
			[]call{{"PATCH " + entity + "/attrs/bareObject", context + `,"type":"Property","value":[{"b":2}]}`}}},
		"an object that becomes a list": {`,"bareObject":{"type":"Property","value":[{"b":2},{"b":3}]}`,
			[]call{{"PATCH " + entity, context + `,"bareObject":{"type":"Property","value":[{"b":2},{"b":3}]}}`}}},
		"a list that becomes an object": {`,"nestedList":{"type":"Property","value":{"a":{"c":null,"d":1}}}`,
			[]call{{"PATCH " + entity, context + `,"nestedList":{"type":"Property","value":{"a":{"d":1}}}}`}}},
		"a new object": {`,"added":{"type":"Property","value":{"a":null,"b":[{"c":null,"d":1}]}}`,
			[]call{{"POST " + entity + "/attrs?options=noOverwrite", context + `,"added":{"type":"Property","value":{"b":[{"d":1}]}}}`}}},
		"new attributes": {`,"id":"urn:ngsi-ld:Device:1","type":"Device","added":{"type":"Property","value":5},"owner":{"type":"Relationship","object":"urn:x"}`,
			[]call{{"POST " + entity + "/attrs?options=noOverwrite", context + `,"added":{"type":"Property","value":5},"owner":{"type":"Relationship","object":"urn:x"}}`}}},
		"an attribute that exists with a short name": {`,"added":{"type":"Property","value":5},"https://example.org/timed":{"type":"Property","value":2,` + at + `}`,
			[]call{
				{"POST " + entity + "/attrs?options=noOverwrite", context + `,"added":{"type":"Property","value":5},"https://example.org/timed":{"type":"Property","value":2,` + at + `}}`},
				{"PATCH " + entity + "/attrs/https://example.org/timed", context + `,` + at + `,"type":"Property","value":2}`},
			}},
		"all": {`,"timed":{"type":"Property","value":2,` + at + `},"bare":{"type":"Property","value":1,` + at + `},"bareText":{"type":"Property","value":"b",` + at + `},"added":{"type":"Property","value":5}`,
			[]call{
				{"POST " + entity + "/attrs?options=noOverwrite", context + `,"added":{"type":"Property","value":5}}`},
				{"PATCH " + entity + "/attrs/bare", context + `,` + at + `,"type":"Property","value":1}`},
				{"PATCH " + entity + "/attrs/bareText", context + `,` + at + `,"type":"Property","value":"b"}`},
				{"PATCH " + entity, context + `,"timed":{"type":"Property","value":2,` + at + `}}`},
			}},
	} {
		t.Run(name, func(t *testing.T) {
			source := newContextSource(t)
			broker, err := New(t.Context(), withDefaultTestConfig(source.URL, ""))
			if err != nil {
				t.Fatal(err)
			}
			headers := map[string][]string{"Content-Type": {"application/ld+json"}}
			if _, err := broker.MergeEntity(t.Context(), "testtenant", "urn:ngsi-ld:Device:1", fragment(t, tc.attributes), headers); err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(source.calls, tc.want) {
				t.Errorf("got  %q\nwant %q", source.calls, tc.want)
			}
		})
	}
}

func TestMergeEntityStopsAtTheFirstError(t *testing.T) {
	for fail, requests := range map[string]int{"/attrs": 1, "/attrs/bare": 2, "Device:1": 3} {
		source := newContextSource(t)
		source.fail = fail
		broker, _ := New(t.Context(), withDefaultTestConfig(source.URL, ""))
		f := fragment(t, `,"added":{"type":"Property","value":5},"bare":{"type":"Property","value":1,"unitCode":"CEL"},"timed":{"type":"Property","value":2}`)
		_, err := broker.MergeEntity(t.Context(), "testtenant", "urn:ngsi-ld:Device:1", f, map[string][]string{})
		if !errors.Is(err, ngsierrors.ErrBadRequest) || len(source.calls) != requests {
			t.Errorf("%s: %v after %d requests, want %d", fail, err, len(source.calls), requests)
		}
	}
}

func TestMergesOfObjectsWaitForEachOther(t *testing.T) {
	const entity = `{"@context":"` + entities.DefaultContextURL + `","id":"urn:ngsi-ld:Device:1","type":"Device","object":{"type":"Property","value":%s}}`
	var mu sync.Mutex
	stored := `{"b":{}}`
	source := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		if r.Method == http.MethodGet {
			_, _ = fmt.Fprintf(w, entity, stored)
			return
		}
		attribute := struct{ Value json.RawMessage }{}
		_ = json.NewDecoder(r.Body).Decode(&attribute)
		stored = string(attribute.Value)
		w.WriteHeader(http.StatusNoContent)
	}))
	defer source.Close()
	broker, _ := New(t.Context(), withDefaultTestConfig(source.URL, ""))

	var wg sync.WaitGroup
	for i := range 20 {
		f := fragment(t, fmt.Sprintf(`,"object":{"type":"Property","value":{"b":{"k%02d":1}}}`, i))
		wg.Go(func() {
			if _, err := broker.MergeEntity(t.Context(), "testtenant", "urn:ngsi-ld:Device:1", f, map[string][]string{}); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	mu.Lock()
	if keys := strings.Count(stored, `"k`); keys != 20 {
		t.Errorf("%d of 20 changes are left: %s", keys, stored)
	}
	mu.Unlock()

	locks := newObjectLocks()
	unlock, err := locks.lock(t.Context(), "t", "id")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := locks.lock(ctx, "t", "id"); !errors.Is(err, context.Canceled) {
		t.Errorf("got %v", err)
	}
	unlock()
	if _, err := locks.lock(t.Context(), "t", "id"); err != nil {
		t.Error(err)
	}
}

// An object cannot be merged if we do not know what is stored, and must not lose the keys that are not in the fragment.
func TestMergeEntityDoesNotReplaceAnObjectThatItDidNotFind(t *testing.T) {
	source := newContextSource(t)
	broker, _ := New(t.Context(), withDefaultTestConfig(source.URL, ""))
	f := fragment(t, `,"https://example.org/timed":{"type":"Property","value":{"a":1}}`)
	_, err := broker.MergeEntity(t.Context(), "testtenant", "urn:ngsi-ld:Device:1", f, map[string][]string{})
	if !errors.Is(err, ngsierrors.ErrAlreadyExists) || len(source.calls) != 1 {
		t.Errorf("%v after %q", err, source.calls)
	}
}

// Many of these make Mintaka fail to answer with the history of the entity, and Orion-LD does not store empty keys.
func TestObjectsThatAreNotSupported(t *testing.T) {
	const id = "urn:ngsi-ld:Device:1"
	writes := map[string]func(cim.ContextInformationManager, *testing.T, string) error{
		"create": func(b cim.ContextInformationManager, t *testing.T, attributes string) error {
			e, err := entities.NewFromJSON([]byte(`{"@context":["` + entities.DefaultContextURL + `"],"id":"` + id + `","type":"Device"` + attributes + `}`))
			if err != nil {
				t.Fatal(err)
			}
			_, err = b.CreateEntity(t.Context(), "testtenant", e, map[string][]string{})
			return err
		},
		"merge": func(b cim.ContextInformationManager, t *testing.T, attributes string) error {
			_, err := b.MergeEntity(t.Context(), "testtenant", id, fragment(t, attributes), map[string][]string{})
			return err
		},
		"update all": func(b cim.ContextInformationManager, t *testing.T, attributes string) error {
			_, err := b.UpdateEntityAttributes(t.Context(), "testtenant", id, fragment(t, attributes), map[string][]string{})
			return err
		},
		"update one": func(b cim.ContextInformationManager, t *testing.T, attributes string) error {
			_, err := b.UpdateEntityAttribute(t.Context(), "testtenant", id, "x", fragment(t, attributes), map[string][]string{})
			return err
		},
		"append": func(b cim.ContextInformationManager, t *testing.T, attributes string) error {
			_, err := b.AppendEntityAttributes(t.Context(), "testtenant", id, fragment(t, attributes), true, map[string][]string{})
			return err
		},
	}
	for name, write := range writes {
		for _, value := range []string{
			`{"":1}`, `{"@context":"http://example.org"}`, `{"@id":5}`, `{"@type":"T","a":1}`, `{"@type":"Date","@value":"2026-12-30"}`,
			`{"@type":"DateTime","@value":5}`, `{"a":{"@type":"DateTime","@value":"2026-12-30T10:00:00Z","b":1}}`, `{"a":[[{"@foo":1}]]}`,
			`{"a":["b",{"c":"urn:ngsi-ld:null"}]}`,
		} {
			source := newContextSource(t)
			broker, _ := New(t.Context(), withDefaultTestConfig(source.URL, ""))
			err := write(broker, t, `,"x":{"type":"Property","value":`+value+`}`)
			if !errors.Is(err, ngsierrors.ErrBadRequest) || len(source.calls) != 0 {
				t.Errorf("%s %s: %v, %q", name, value, err, source.calls)
			}
		}

		source := newContextSource(t)
		broker, _ := New(t.Context(), withDefaultTestConfig(source.URL, ""))
		err := write(broker, t, `,"x":{"type":"Property","value":[{"@foo":1},[{"":1},{"a":1}],{"b":"urn:ngsi-ld:null"},{"@type":"DateTime","@value":"2026-12-30T10:00:00Z"}]}`)
		const list = `"value":[[{"a":1}],{"@type":"DateTime","@value":"2026-12-30T10:00:00Z"}]`
		if name == "create" {
			err = nil // The answer has no location, but that is not what we test
		}
		if err != nil || len(source.calls) != 1 || !strings.Contains(source.calls[0].body, list) {
			t.Errorf("%s: %v, %q", name, err, source.calls)
		}

		if name == "merge" {
			continue
		}
		source = newContextSource(t)
		broker, _ = New(t.Context(), withDefaultTestConfig(source.URL, ""))
		if err := write(broker, t, `,"x":{"type":"Property","value":{"a":"urn:ngsi-ld:null"}}`); !errors.Is(err, ngsierrors.ErrBadRequest) {
			t.Errorf("%s: %v", name, err)
		}
		_ = write(broker, t, `,"x":{"type":"Property","value":{"a":null,"b":{"c":null}}}`)
		if len(source.calls) != 1 || !strings.Contains(source.calls[0].body, `"value":{"b":{}}`) {
			t.Errorf("%s: %q", name, source.calls)
		}
	}
}

func TestMergeEntityGivesOneNotification(t *testing.T) {
	notified := make(chan struct{}, 8)
	receiver := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { notified <- struct{}{} }))
	defer receiver.Close()
	source := newContextSource(t)
	broker, _ := New(t.Context(), withDefaultTestConfig(source.URL, receiver.URL))
	_ = broker.Start()
	defer broker.Stop()
	f := fragment(t, `,"added":{"type":"Property","value":5},"bare":{"type":"Property","value":1,"unitCode":"CEL"},"timed":{"type":"Property","value":2}`)
	if _, err := broker.MergeEntity(t.Context(), "testtenant", "urn:ngsi-ld:Device:1", f, map[string][]string{}); err != nil {
		t.Fatal(err)
	}
	select {
	case <-notified:
	case <-time.After(5 * time.Second):
		t.Fatal("no notification")
	}
	select {
	case <-notified:
		t.Error("more than one notification")
	case <-time.After(100 * time.Millisecond):
	}
}

// The names of the attributes are only the same if the entity is read with the context that the client uses.
func TestMergeEntityReadsTheEntityWithTheContextOfTheClient(t *testing.T) {
	const other = "https://example.org/context.jsonld"
	for context, want := range map[string]string{
		`"` + other + `"`: other,
		`["` + other + `","` + entities.DefaultContextURL + `"]`:                               entities.DefaultContextURL,
		`"` + entities.DefaultContextURL + `"`:                                                 entities.DefaultContextURL,
		`["https://uri.etsi.org/ngsi-ld/v1/ngsi-ld-core-context-v1.6.jsonld","` + other + `"]`: other,
		`"https://uri.etsi.org/ngsi-ld/v1/ngsi-ld-core-context-v1.6.jsonld"`:                   "https://uri.etsi.org/ngsi-ld/v1/ngsi-ld-core-context-v1.6.jsonld",
	} {
		source := newContextSource(t)
		broker, _ := New(t.Context(), withDefaultTestConfig(source.URL, ""))
		f, err := entities.NewFragmentFromJSON([]byte(`{"@context":` + context + `,"timed":{"type":"Property","value":2}}`))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := broker.MergeEntity(t.Context(), "testtenant", "urn:ngsi-ld:Device:1", f, map[string][]string{}); err != nil {
			t.Fatal(err)
		}
		// The notifier may already have read the updated entity too
		source.mu.Lock()
		if len(source.links) == 0 || !strings.HasPrefix(source.links[0], "<"+want+">;") {
			t.Errorf("%s: read with %q", context, source.links)
		}
		source.mu.Unlock()
	}
}

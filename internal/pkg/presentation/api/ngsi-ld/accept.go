package ngsild

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
)

const (
	contentTypeGeoJSON string = "application/geo+json"
	contentTypeJSON    string = "application/json"
	contentTypeJSONLD  string = "application/ld+json"
)

// responseContentType returns the first supported content type that the client accepts. Clients that accept anything,
// or nothing that is supported, get JSON-LD.
func responseContentType(r *http.Request, supported ...string) string {
	accept := strings.Join(r.Header.Values("Accept"), ",")

	for _, contentType := range supported {
		if strings.Contains(accept, contentType) {
			return contentType
		}
	}

	return contentTypeJSONLD
}

// headersForReading returns the headers of a request to a context source. The context must be in the body of the
// response, whatever the client accepts, since entities without a context cannot be decoded.
func headersForReading(r *http.Request) map[string][]string {
	headers := extractHeaders(r, "Link")
	headers["Accept"] = []string{contentTypeJSONLD}
	return headers
}

// formatResponse moves the context of marshalled entities to a Link header if the response is plain JSON.
func formatResponse(w http.ResponseWriter, contentType string, body []byte) ([]byte, error) {
	if contentType != contentTypeJSON {
		return body, nil
	}

	body, context, err := removeContext(body)
	if err == nil && context != "" {
		w.Header().Add("Link", fmt.Sprintf(`<%s>; rel="http://www.w3.org/ns/json-ld#context"; type="application/ld+json"`, context))
	}

	return body, err
}

func removeContext(body []byte) ([]byte, string, error) {
	var entity map[string]json.RawMessage
	var entities []map[string]json.RawMessage
	var result any = &entity

	if bytes.HasPrefix(body, []byte("[")) {
		result = &entities
	}
	if err := json.Unmarshal(body, result); err != nil {
		return nil, "", err
	}
	if entity != nil {
		entities = append(entities, entity)
	}

	context := ""
	for _, e := range entities {
		contexts := []string{}
		if json.Unmarshal(e["@context"], &contexts) == nil && len(contexts) > 0 {
			context = contexts[0]
		}
		delete(e, "@context")
	}

	body, err := json.Marshal(result)
	return body, context, err
}

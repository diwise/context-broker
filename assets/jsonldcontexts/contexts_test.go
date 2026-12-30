package jsonldcontexts

import (
	"encoding/json"
	"os"
	"testing"

	"github.com/matryer/is"
)

// Orion-LD rejects an entity when the context gives one of its attributes the type @id or DateTime, whatever
// value the attribute has. That can not be avoided for the names in the core context, since they are reserved.
func TestDefaultContextHasNoAttributesThatOrionRejects(t *testing.T) {
	is := is.New(t)

	b, err := os.ReadFile("default-context.jsonld")
	is.NoErr(err)

	terms, core := termsIn(t, b), termsIn(t, CoreContext)
	is.True(len(terms) > 1000)

	for name, term := range terms {
		definition, ok := term.(map[string]any)
		if _, reserved := core[name]; !ok || reserved {
			continue
		}

		if definition["@type"] == "@id" || definition["@type"] == "DateTime" {
			t.Errorf("%s has type %s, but should only have an IRI", name, definition["@type"])
		}
	}
}

func termsIn(t *testing.T, b []byte) map[string]any {
	t.Helper()

	document := struct {
		Context map[string]any `json:"@context"`
	}{}

	if err := json.Unmarshal(b, &document); err != nil {
		t.Fatal(err)
	}

	return document.Context
}

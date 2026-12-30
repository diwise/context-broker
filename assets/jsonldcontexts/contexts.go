package jsonldcontexts

import _ "embed"

// CoreContext is the NGSI-LD core context that our context sources use
//
//go:embed ngsi-ld-core-context-v1.6.jsonld
var CoreContext []byte

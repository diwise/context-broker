package ngsild

import "testing"

// Orion-LD groups the attributes by reason. The specification, and our own API, has one reason for each attribute.
func TestUpdateEntityAttributesResultHasTheNamesOfTheAttributes(t *testing.T) {
	for name, tc := range map[string]struct{ body, want string }{
		"Orion-LD": {`{"notUpdated":[{"statusCode":404,"title":"Attribute Not Found","attributes":["humidity","co2"]},{"statusCode":400,"title":"Bad Input","detail":"text","attributes":["name"]}],"updated":["temperature"]}`,
			`{"updated":["temperature"],"notUpdated":[{"attributeName":"humidity","reason":"Attribute Not Found"},{"attributeName":"co2","reason":"Attribute Not Found"},{"attributeName":"name","reason":"Bad Input: text"}]}`},
		"the specification": {`{"updated":["temperature"],"notUpdated":[{"attributeName":"humidity","reason":"not found"}]}`,
			`{"updated":["temperature"],"notUpdated":[{"attributeName":"humidity","reason":"not found"}]}`},
		"all updated": {`{"updated":["temperature"],"notUpdated":[]}`, `{"updated":["temperature"],"notUpdated":null}`},
	} {
		result, err := NewUpdateEntityAttributesResult([]byte(tc.body))
		if err != nil {
			t.Fatal(err)
		}
		if got := string(result.Bytes()); got != tc.want {
			t.Errorf("%s:\n got %s\nwant %s", name, got, tc.want)
		}
	}
	if result, err := NewUpdateEntityAttributesResult(nil); err != nil || result.IsMultiStatus() {
		t.Errorf("no body: %v, %v", result, err)
	}
	if _, err := NewUpdateEntityAttributesResult([]byte("{")); err == nil {
		t.Error("want an error for invalid JSON")
	}
}

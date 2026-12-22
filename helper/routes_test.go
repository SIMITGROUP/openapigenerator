package helper

import (
	"testing"

	"github.com/getkin/kin-openapi/openapi3"
)

const testDocument = `
openapi: 3.0.0
info: {title: Shop, version: "1"}
paths:
  /items:
    post:
      operationId: SaveItem
      requestBody:
        content:
          application/xml: {schema: {$ref: "#/components/schemas/Other"}}
          application/json: {schema: {$ref: "#/components/schemas/Item"}}
      responses:
        "404": {description: Missing, content: {application/json: {schema: {$ref: "#/components/schemas/Other"}}}}
        "400": {description: Bad, content: {application/json: {schema: {$ref: "#/components/schemas/Error"}}}}
        "204": {description: No change}
        "202": {description: Accepted, content: {application/json: {schema: {$ref: "#/components/schemas/Other"}}}}
        "201":
          description: Created
          headers:
            X-B: {schema: {type: string}}
            X-A: {description: No schema}
          content:
            application/hal+json: {schema: {$ref: "#/components/schemas/Other"}}
            application/json: {schema: {$ref: "#/components/schemas/Item"}}
        "200": {description: Text, content: {text/plain: {schema: {type: string}}}}
components:
  schemas:
    Item: {type: object}
    Other: {type: object}
    Error: {type: object}
`

func TestGetRequestHandleIsStable(t *testing.T) {
	doc, err := openapi3.NewLoader().LoadFromData([]byte(testDocument))
	if err != nil {
		t.Fatal(err)
	}
	for name := range doc.Components.Schemas {
		AllSchemas[name] = Model_SchemaSetting{ModelName: GetModelName(name)}
	}

	// The order of a map is random, so one run proves nothing.
	for i := 0; i < 50; i++ {
		delete(AllRequestHandles, "SaveItem")
		handle := GetRequestHandle("POST", "/items", doc.Paths["/items"].Post)

		if handle.HttpStatusCode != 201 || handle.ErrHttpStatusCode != 400 {
			t.Fatalf("status = %d and %d, want 201 and 400", handle.HttpStatusCode, handle.ErrHttpStatusCode)
		}
		if handle.ContentType != "application/json" {
			t.Fatalf("content type = %q, want application/json", handle.ContentType)
		}
		if got := handle.ResponseSchema.ModelName; got != "Model_Item" {
			t.Fatalf("response schema = %q, want Model_Item", got)
		}
		if got := handle.ErrResponseSchema.ModelName; got != "Model_Error" {
			t.Fatalf("error schema = %q, want Model_Error", got)
		}
		if got := handle.RequestBodies.RequestSchema.ModelName; got != "Model_Item" {
			t.Fatalf("request schema = %q, want Model_Item", got)
		}
		if h := handle.Headers; len(h) != 2 || h[0].Name != "X-A" || h[1].Name != "X-B" {
			t.Fatalf("headers = %v, want X-A and X-B", h)
		}
	}
}

func TestSelectContentType(t *testing.T) {
	ref := &openapi3.MediaType{Schema: openapi3.NewSchemaRef("#/components/schemas/Item", openapi3.NewObjectSchema())}
	inline := &openapi3.MediaType{Schema: openapi3.NewStringSchema().NewRef()}
	list := &openapi3.MediaType{Schema: openapi3.NewArraySchema().NewRef()}
	list.Schema.Value.Items = ref.Schema

	tests := map[string]struct {
		content openapi3.Content
		want    string
	}{
		"json first":         {openapi3.Content{"application/hal+json": ref, "application/json": ref}, "application/json"},
		"first by name":      {openapi3.Content{"text/b": ref, "text/a": ref, "text/c": ref}, "text/a"},
		"json without a ref": {openapi3.Content{"application/json": inline, "application/xml": ref}, "application/xml"},
		"array of ref":       {openapi3.Content{"text/a": inline, "text/b": list}, "text/b"},
		"nothing usable":     {openapi3.Content{"text/b": inline, "text/a": {}}, "text/a"},
		"empty":              {nil, ""},
	}
	for name, test := range tests {
		for i := 0; i < 50; i++ {
			if got := selectContentType(test.content); got != test.want {
				t.Fatalf("%s: got %q, want %q", name, got, test.want)
			}
		}
	}
}

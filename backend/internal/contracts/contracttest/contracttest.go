// Package contracttest validates real HTTP responses against the OpenAPI
// contracts in contracts/. Used by tests only.
package contracttest

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"testing"

	"github.com/getkin/kin-openapi/openapi3"
	"github.com/getkin/kin-openapi/openapi3filter"
	"github.com/getkin/kin-openapi/routers"
	"github.com/getkin/kin-openapi/routers/legacy"
)

// Validator checks responses against one OpenAPI document.
type Validator struct {
	doc    *openapi3.T
	router routers.Router
}

// Load parses and validates the OpenAPI document at path.
func Load(t *testing.T, path string) *Validator {
	t.Helper()
	doc, err := openapi3.NewLoader().LoadFromFile(path)
	if err != nil {
		t.Fatalf("sözleşme okunamadı (%s): %v", path, err)
	}
	if err := doc.Validate(context.Background()); err != nil {
		t.Fatalf("sözleşme geçerli bir OpenAPI belgesi değil (%s): %v", path, err)
	}
	router, err := legacy.NewRouter(doc)
	if err != nil {
		t.Fatalf("sözleşme yönlendiricisi oluşturulamadı: %v", err)
	}
	return &Validator{doc: doc, router: router}
}

// Validate returns an error if the response does not match the contract for req.
// req's URL must use the contract's server URL (e.g. http://127.0.0.1:8410/api/v1/...).
func (v *Validator) Validate(req *http.Request, status int, header http.Header, body []byte) error {
	route, pathParams, err := v.router.FindRoute(req)
	if err != nil {
		return err
	}
	input := &openapi3filter.ResponseValidationInput{
		RequestValidationInput: &openapi3filter.RequestValidationInput{
			Request:    req,
			PathParams: pathParams,
			Route:      route,
			Options:    &openapi3filter.Options{AuthenticationFunc: openapi3filter.NoopAuthenticationFunc},
		},
		Status: status,
		Header: header,
		Options: &openapi3filter.Options{
			IncludeResponseStatus: true,
		},
	}
	input.SetBodyBytes(body)
	return openapi3filter.ValidateResponse(req.Context(), input)
}

// ValidateSchema checks a JSON document against a named component schema
// (e.g. an SSE payload, which openapi3filter cannot validate).
func (v *Validator) ValidateSchema(name string, body []byte) error {
	ref, ok := v.doc.Components.Schemas[name]
	if !ok || ref.Value == nil {
		return fmt.Errorf("sözleşmede %q şeması yok", name)
	}
	var value any
	if err := json.Unmarshal(body, &value); err != nil {
		return fmt.Errorf("geçersiz JSON: %w", err)
	}
	return ref.Value.VisitJSON(value, openapi3.MultiErrors())
}

package service

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/invoice"
	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
	"github.com/shopspring/decimal"
)

func TestValidateInvoiceSpecs(t *testing.T) {
	for _, tc := range []struct {
		name  string
		specs []InvoiceSpec
		valid bool
	}{
		{name: "omitted", valid: true},
		{name: "empty list", specs: []InvoiceSpec{}, valid: true},
		{name: "model only", specs: []InvoiceSpec{{Spec: "标准版"}}, valid: true},
		{name: "unit only", specs: []InvoiceSpec{{Unit: "套"}}, valid: true},
		{name: "small positive values", specs: []InvoiceSpec{{Quantity: "0.000001", UnitPrice: "500.123456"}}, valid: true},
		{name: "empty item", specs: []InvoiceSpec{{}}},
		{name: "blank item", specs: []InvoiceSpec{{Spec: " "}}},
		{name: "zero quantity", specs: []InvoiceSpec{{Quantity: "0.000000"}}},
		{name: "negative price", specs: []InvoiceSpec{{UnitPrice: "-1"}}},
		{name: "excess precision", specs: []InvoiceSpec{{Quantity: "1.1234567"}}},
		{name: "exponent", specs: []InvoiceSpec{{Quantity: "1e2"}}},
		{name: "long model", specs: []InvoiceSpec{{Spec: strings.Repeat("中", 101)}}},
		{name: "long unit", specs: []InvoiceSpec{{Unit: strings.Repeat("中", 31)}}},
		{name: "too many items", specs: make([]InvoiceSpec, 51)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if err := validateInvoiceSpecs(tc.specs); (err == nil) != tc.valid {
				t.Fatalf("validateInvoiceSpecs() = %v, valid = %v", err, tc.valid)
			}
		})
	}
}

func TestMarshalInvoicePayloadIncludesSpecsAndLimitsBody(t *testing.T) {
	var input InvoiceApplicationInput
	if err := json.Unmarshal([]byte(`{"invoice_type":"电子普通发票","title":"客户","category":"咨询服务费","invoice_specs":[{"quantity":"2","unitPrice":500.123456}]}`), &input); err != nil {
		t.Fatal(err)
	}
	input.InvoiceRemark = strings.Repeat("中", 1000)
	body, err := marshalInvoicePayload(input, decimal.NewFromInt(1000), "persisted-order")
	if err != nil {
		t.Fatal(err)
	}
	var payload agentInvoiceRequest
	if err := json.Unmarshal(body, &payload); err != nil {
		t.Fatal(err)
	}
	if len(payload.InvoiceSpecs) != 1 || payload.InvoiceSpecs[0].Quantity != "2" || payload.InvoiceSpecs[0].UnitPrice != "500.123456" {
		t.Fatalf("unexpected invoice specs: %#v", payload.InvoiceSpecs)
	}
	if payload.Amount != "1000.00" || payload.ClientOrderNo != "persisted-order" {
		t.Fatalf("unexpected order snapshot: %#v", payload)
	}
	if !strings.Contains(string(body), `"quantity":"2"`) || !strings.Contains(string(body), `"unitPrice":"500.123456"`) {
		t.Fatalf("decimal invoice fields must be sent as strings: %s", body)
	}
	input.InvoiceSpecs = []InvoiceSpec{{Quantity: json.Number(strings.Repeat("1", invoice.MaxRequestBytes))}}
	if _, err := marshalInvoicePayload(input, decimal.NewFromInt(1000), "persisted-order"); infraerrors.Code(err) != 413 {
		t.Fatalf("oversized request should fail before reserving balance: %v", err)
	}
}

func TestEnterpriseRejectionPreservesDetailsAndUnknownSubmission(t *testing.T) {
	apiErr := &invoice.APIError{StatusCode: 422, Code: "ENTERPRISE_VERIFY_FAILED", Message: "核验未通过", Data: json.RawMessage(`{"status":"mismatch","suggested":{"title":"标准企业抬头"}}`)}
	err := infraerrors.FromError(mapInvoiceAPIError(apiErr))
	if err.Code != 422 || err.Metadata["enterprise_verification"] != string(apiErr.Data) {
		t.Fatalf("lost enterprise verification details: %#v", err)
	}
	if !definitiveInvoiceRejection(apiErr, false) {
		t.Fatal("first submission verification failure must release the reservation")
	}
	if definitiveInvoiceRejection(apiErr, true) {
		t.Fatal("a retry must preserve an earlier submission with an unknown outcome")
	}
}

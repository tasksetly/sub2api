package service

import (
	"encoding/json"
	"strings"

	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
)

type InvoiceSpec struct {
	Spec      string      `json:"spec,omitempty"`
	Unit      string      `json:"unit,omitempty"`
	Quantity  json.Number `json:"quantity,omitempty"`
	UnitPrice json.Number `json:"unitPrice,omitempty"`
}

// Preserve decimal precision when the upstream parses the JSON with JavaScript.
func (s InvoiceSpec) MarshalJSON() ([]byte, error) {
	return json.Marshal(struct {
		Spec      string `json:"spec,omitempty"`
		Unit      string `json:"unit,omitempty"`
		Quantity  string `json:"quantity,omitempty"`
		UnitPrice string `json:"unitPrice,omitempty"`
	}{
		Spec:      s.Spec,
		Unit:      s.Unit,
		Quantity:  s.Quantity.String(),
		UnitPrice: s.UnitPrice.String(),
	})
}

func validateInvoiceSpecs(specs []InvoiceSpec) error {
	if len(specs) > 50 {
		return infraerrors.BadRequest("INVALID_INVOICE_SPECS", "invoice specs may contain at most 50 entries")
	}
	for _, item := range specs {
		if len([]rune(item.Spec)) > 100 || len([]rune(item.Unit)) > 30 {
			return infraerrors.BadRequest("INVALID_INVOICE_SPECS", "invoice spec or unit exceeds its length limit")
		}
		if strings.TrimSpace(item.Spec) == "" && strings.TrimSpace(item.Unit) == "" && item.Quantity == "" && item.UnitPrice == "" {
			return infraerrors.BadRequest("INVALID_INVOICE_SPECS", "each invoice spec must contain at least one field")
		}
		for _, value := range []string{item.Quantity.String(), item.UnitPrice.String()} {
			if value == "" {
				continue
			}
			whole, fraction, hasFraction := strings.Cut(value, ".")
			if whole == "" || strings.Trim(whole, "0123456789") != "" ||
				(hasFraction && (fraction == "" || len(fraction) > 6 || strings.Trim(fraction, "0123456789") != "")) ||
				strings.Trim(whole+fraction, "0") == "" {
				return infraerrors.BadRequest("INVALID_INVOICE_SPECS", "quantity and unit price must be positive decimals with at most six decimal places")
			}
		}
	}
	return nil
}

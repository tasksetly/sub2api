package invoice

import "testing"

func TestRequestSignatureMatchesDocumentedVector(t *testing.T) {
	body := []byte(`{"clientOrderNo":"T-1","amount":"100.00"}`)
	got := requestSignature(
		"wallet-test-vector",
		"POST",
		"/openapi/v1/orders?a=1&z=2",
		"1792790400000",
		"00112233445566778899aabbccddeeff",
		body,
	)
	const want = "cf63895a0f795d6655b39ae31c872a8f93a4f84020579807b31392d3fce09104"
	if got != want {
		t.Fatalf("requestSignature() = %s, want %s", got, want)
	}
}

func TestCanonicalRequestTargetSortsAndRejectsRepeatedQueryNames(t *testing.T) {
	got, err := canonicalRequestTarget("/openapi/v1/orders?z=2&a=1")
	if err != nil {
		t.Fatalf("canonicalRequestTarget() error = %v", err)
	}
	if want := "/openapi/v1/orders?a=1&z=2"; got != want {
		t.Fatalf("canonicalRequestTarget() = %q, want %q", got, want)
	}
	if _, err := canonicalRequestTarget("/openapi/v1/orders?clientOrderNo=x&client%4FrderNo=y"); err == nil {
		t.Fatal("canonicalRequestTarget() accepted duplicate encoded parameter names")
	}
}

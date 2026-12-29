package ai

import "testing"

func TestGoogleErrorReasonKeepsOnlyIdentifiers(t *testing.T) {
	// Arrange
	body := []byte(`{"error":{"code":429,"message":"echo <script> secret","status":"RESOURCE_EXHAUSTED",
	"details":[{"@type":"type.googleapis.com/google.rpc.QuotaFailure","violations":[
	{"quotaId":"GenerateRequestsPerDayPerProjectPerModel-FreeTier"},{"quotaId":"bad id with spaces"}]},
	{"@type":"type.googleapis.com/google.rpc.ErrorInfo","reason":"API_KEY_INVALID"}]}}`)

	// Act
	got := googleErrorReason(body)

	// Assert
	want := " status=RESOURCE_EXHAUSTED quota=GenerateRequestsPerDayPerProjectPerModel-FreeTier reason=API_KEY_INVALID"
	if got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
	if googleErrorReason([]byte("not json")) != "" {
		t.Fatal("non-JSON bodies must give no reason")
	}
}

func TestGeminiThinkingOnlyForGemini3(t *testing.T) {
	if g := geminiThinkingFor("gemini-3.8-flash"); g == nil || g.ThinkingLevel != "low" {
		t.Fatalf("gemini 3 must think at low level, got %+v", g)
	}
	if geminiThinkingFor("gemini-2.5-flash") != nil {
		t.Fatal("older models must not receive thinkingLevel")
	}
}

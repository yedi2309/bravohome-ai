package audit

import (
	"bytes"
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/yedi2309/bravohome-ai/backend/internal/application/ports/out"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain/vo"
)

func TestRecordWritesStructuredJSONWithoutSecrets(t *testing.T) {
	var buf bytes.Buffer
	l := New(&buf)
	actor := vo.NewID()
	tenant := vo.MustTenantID(vo.NewID())

	l.Record(context.Background(), out.AuditRecord{
		Event: out.AuditLoginFailure, Actor: &actor, Tenant: &tenant, Outcome: out.OutcomeFailure,
		At: time.Date(2026, 12, 7, 10, 0, 0, 0, time.UTC),
		Detail: map[string]string{
			"ip": "203.0.113.7", "reason": "bad credentials\nforged=line",
			"password": "hunter2hunter2", "Authorization": "Bearer bh_xxx", "email": "ana@example.com",
			"api_key_id": "should-not-appear", "sessionToken": "abc",
		},
	})

	var got map[string]any
	if err := json.Unmarshal(buf.Bytes(), &got); err != nil {
		t.Fatalf("not one JSON line: %v (%s)", err, buf.String())
	}
	if got["event"] != "auth.login.failure" || got["outcome"] != "failure" || got["level"] != "warn" ||
		got["actor"] != actor.String() || got["tenant"] != tenant.String() || got["log"] != "audit" {
		t.Fatalf("unexpected record %v", got)
	}
	detail := got["detail"].(map[string]any)
	if detail["ip"] != "203.0.113.7" || detail["reason"] != "bad credentials forged=line" {
		t.Fatalf("detail = %v", detail)
	}
	for _, leaked := range []string{"hunter2", "bh_xxx", "ana@example.com", "should-not-appear", "abc\""} {
		if strings.Contains(buf.String(), leaked) {
			t.Fatalf("leaked %q in %s", leaked, buf.String())
		}
	}
}

func TestValuesAreTruncated(t *testing.T) {
	d := SanitizeDetail(map[string]string{"path": strings.Repeat("a", 1000)})

	if len([]rune(d["path"])) != maxValueLen+1 {
		t.Fatalf("len = %d", len([]rune(d["path"])))
	}
}

func TestSuccessIsInfo(t *testing.T) {
	var buf bytes.Buffer
	New(&buf).Record(context.Background(), out.AuditRecord{Event: out.AuditLoginSuccess, Outcome: out.OutcomeSuccess})

	if !strings.Contains(buf.String(), `"level":"info"`) {
		t.Fatal(buf.String())
	}
}

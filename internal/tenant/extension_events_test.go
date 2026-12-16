package tenant

import (
	"net/http"
	"testing"
	"time"

	"github.com/OpenTodoApp/opentodo/internal/extensions"
	"github.com/OpenTodoApp/opentodo/internal/jobs"
	opsync "github.com/OpenTodoApp/opentodo/internal/sync"
)

func TestDemoExtensionRecoversAfterTenantRestart(t *testing.T) {
	ctx := t.Context()
	dir := t.TempDir()
	now := time.Now()
	open := func(at time.Time) *Tenant {
		t.Helper()
		tn, err := Open(ctx, testConfig(dir), Options{Version: "test", Web: http.NotFoundHandler(),
			Now: func() time.Time { return at }})
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { tn.Close() })
		return tn
	}
	tn := open(now)
	exec := func(statement string) {
		t.Helper()
		if _, err := tn.DB.Exec(statement); err != nil {
			t.Fatal(err)
		}
	}
	exec(`INSERT INTO users(id,email,password_hash,created_at) VALUES('u','u@example.com','',0)`)
	enable := func(on bool) {
		t.Helper()
		if err := tn.Extensions.SetEnabled(ctx, "demo", on); err != nil {
			t.Fatal(err)
		}
	}
	enable(true)
	// Invalid Demo state injects a real handler failure without a production hook.
	exec(`INSERT INTO gameoftodo_extension_data(plugin,user_id,key,value) VALUES('demo','u','state','[]')`)
	completion := opsync.Op{ID: "finish-1", Entity: "task", EntityID: "t", Field: "completed_at",
		Value: opsync.JSONOf(now.UnixMilli()), Device: "offline-phone", TS: now.UnixMilli()}
	apply := func(op opsync.Op) opsync.ApplyResult {
		t.Helper()
		res, err := tn.Sync.Apply(ctx, "u", []opsync.Op{op})
		if err != nil || len(res.Rejected) > 0 {
			t.Fatalf("apply: %+v, %v", res, err)
		}
		return res
	}
	apply(completion)
	task, err := tn.Sync.Get(ctx, "u", "task", "t")
	if err != nil || opsync.IsNull(task["completed_at"]) {
		t.Fatalf("core completion failed: %v, %v", task, err)
	}
	if statuses, err := tn.Extensions.List(ctx); err != nil || statuses[0].Error != "Event handler failed" {
		t.Fatalf("missing delivery error = %v, %v", statuses, err)
	}
	job := jobNamed(t, tn, jobs.ExtensionEvents)
	next, ok, err := job.Next(ctx)
	if err != nil || !ok || next.UnixMilli() != now.Add(time.Second).UnixMilli() {
		t.Fatalf("first retry = %v, %v, %v", next, ok, err)
	}
	enable(false)
	reopened := completion
	reopened.ID, reopened.Value, reopened.TS = "reopen", opsync.JSONOf(nil), completion.TS+1
	apply(reopened)
	disabled := completion
	disabled.ID, disabled.TS = "finish-while-off", completion.TS+2
	apply(disabled)
	if err := tn.Close(); err != nil {
		t.Fatal(err)
	}

	tn = open(now.Add(2 * time.Second))
	exec(`UPDATE gameoftodo_extension_data SET value='{"completed":7,"counting":true}' WHERE plugin='demo'`)
	job = jobNamed(t, tn, jobs.ExtensionEvents)
	if _, ok, err := job.Next(ctx); err != nil || ok {
		t.Fatalf("disabled retry was scheduled: %v, %v", ok, err)
	}
	enable(true)
	startJobs(t, tn)
	deadline := time.After(5 * time.Second)
	ticker := time.NewTicker(20 * time.Millisecond)
	defer ticker.Stop()
	count := func() int {
		t.Helper()
		var n int
		if err := tn.DB.QueryRow(`SELECT json_extract(value,'$.completed') FROM gameoftodo_extension_data WHERE plugin='demo'`).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	for count() != 8 {
		select {
		case <-deadline:
			t.Fatal("tenant job did not recover the delivery")
		case <-ticker.C:
		}
	}
	if res := apply(completion); res.Duplicates != 1 {
		t.Fatalf("original upload was not deduplicated: %+v", res)
	}
	job.Run(ctx)
	if n := count(); n != 8 {
		t.Fatalf("Demo count = %d, want 8", n)
	}
	if _, err := tn.Extensions.Call(ctx, "u", extensions.RESTRead, "demo", "stats", nil); err != nil {
		t.Fatal(err)
	}
	var deliveries, attempts int
	if err := tn.DB.QueryRow(`SELECT count(*),max(attempts) FROM gameoftodo_extension_deliveries
		WHERE plugin='demo' AND delivered=1 AND event_id='finish-1'`).Scan(&deliveries, &attempts); err != nil || deliveries != 1 || attempts != 2 {
		t.Fatalf("successful retry = %d, %d, %v", deliveries, attempts, err)
	}
}

func TestExtensionQueueFailureRollsBackCoreWrite(t *testing.T) {
	ctx := t.Context()
	tn := openJobsTenant(t, t.TempDir())
	for _, statement := range []string{
		`INSERT INTO users(id,email,password_hash,created_at) VALUES('u','u@example.com','',0)`,
		`CREATE TRIGGER fail_queue BEFORE INSERT ON gameoftodo_extension_deliveries BEGIN SELECT RAISE(ABORT,'injected storage failure'); END`,
	} {
		if _, err := tn.DB.Exec(statement); err != nil {
			t.Fatal(err)
		}
	}
	if err := tn.Extensions.SetEnabled(ctx, "demo", true); err != nil {
		t.Fatal(err)
	}
	op := opsync.Op{ID: "complete", Entity: "task", EntityID: "t", Field: "completed_at",
		Value: opsync.JSONOf(1234), Device: "phone", TS: time.Now().UnixMilli()}
	if _, err := tn.Sync.Apply(ctx, "u", []opsync.Op{op}); err == nil {
		t.Fatal("completion committed with a broken outbox")
	}
	task, err := tn.Sync.Get(ctx, "u", "task", "t")
	if err != nil || !opsync.IsNull(task["completed_at"]) {
		t.Fatalf("completion survived rollback: %v, %v", task, err)
	}
	if _, err := tn.DB.Exec(`DROP TRIGGER fail_queue`); err != nil {
		t.Fatal(err)
	}
	res, err := tn.Sync.Apply(ctx, "u", []opsync.Op{op})
	if err != nil || res.Applied != 1 {
		t.Fatalf("retry was not accepted: %+v, %v", res, err)
	}
}

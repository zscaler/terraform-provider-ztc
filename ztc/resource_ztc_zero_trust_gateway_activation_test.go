package ztc

import (
	"context"
	"errors"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/zscaler/zscaler-sdk-go/v3/cache"
	"github.com/zscaler/zscaler-sdk-go/v3/zscaler/ztw/services/activation"
)

var (
	ztgwStatusPending = &activation.ECAdminActivation{
		OrgEditStatus:         "EDITS_PRESENT",
		OrgLastActivateStatus: "CAC_ACTV_TIMER",
		AdminStatusMap:        map[string]interface{}{"admin-1": "ADM_EDITING"},
	}
	ztgwStatusCleared = &activation.ECAdminActivation{
		OrgEditStatus:         "EDITS_CLEARED",
		OrgLastActivateStatus: "CAC_ACTV_UI",
		AdminStatusMap:        map[string]interface{}{},
	}
	ztgwActivationDone = &activation.ECAdminActivation{AdminActivateStatus: "ADM_ACTV_DONE"}
)

// fakeZtGatewayActivation returns the given statuses in order (repeating the last one) and
// records every call, so tests can check exactly what was sent and when.
type fakeZtGatewayActivation struct {
	statuses    []*activation.ECAdminActivation
	statusErr   error
	forceResp   *activation.ECAdminActivation
	forceErr    error
	calls       []string
	statusReads int
	// cachedStatusReads counts status reads that could be served from the SDK cache.
	cachedStatusReads int
}

func (f *fakeZtGatewayActivation) client() ztGatewayActivationClient {
	return ztGatewayActivationClient{
		getStatus: func(ctx context.Context) (*activation.ECAdminActivation, error) {
			f.calls = append(f.calls, "status")
			if !cache.FreshCacheFromContext(ctx) {
				f.cachedStatusReads++
			}
			if f.statusErr != nil {
				return nil, f.statusErr
			}
			i := f.statusReads
			if i >= len(f.statuses) {
				i = len(f.statuses) - 1
			}
			f.statusReads++
			return f.statuses[i], nil
		},
		forceActivate: func(ctx context.Context) (*activation.ECAdminActivation, error) {
			f.calls = append(f.calls, "force")
			return f.forceResp, f.forceErr
		},
	}
}

func withShortZtGatewayActivationTimings(t *testing.T) {
	t.Helper()
	oldTimeout, oldInterval := ztGatewayActivationTimeout, ztGatewayActivationPollInterval
	ztGatewayActivationTimeout = 50 * time.Millisecond
	ztGatewayActivationPollInterval = 5 * time.Millisecond
	t.Cleanup(func() {
		ztGatewayActivationTimeout, ztGatewayActivationPollInterval = oldTimeout, oldInterval
	})
}

func TestZtGatewayActivation_NoPendingChangesSkipsActivation(t *testing.T) {
	withShortZtGatewayActivationTimings(t)
	f := &fakeZtGatewayActivation{statuses: []*activation.ECAdminActivation{ztgwStatusCleared}}

	wrote := false
	err := withZtGatewayWriteLock(context.Background(), f.client(), "create", func() error {
		f.calls = append(f.calls, "write")
		wrote = true
		return nil
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !wrote {
		t.Fatal("write was not called")
	}
	if got := strings.Join(f.calls, ","); got != "status,write" {
		t.Fatalf("calls = %s, want status,write", got)
	}
}

func TestZtGatewayActivation_PendingChangesActivatedBeforeWrite(t *testing.T) {
	withShortZtGatewayActivationTimings(t)
	f := &fakeZtGatewayActivation{
		statuses:  []*activation.ECAdminActivation{ztgwStatusPending, ztgwStatusPending, ztgwStatusCleared},
		forceResp: ztgwActivationDone,
	}

	err := withZtGatewayWriteLock(context.Background(), f.client(), "update", func() error {
		f.calls = append(f.calls, "write")
		return nil
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	// One check, one forced activation, then status reads until cleared, and only then the write.
	if got := strings.Join(f.calls, ","); got != "status,force,status,status,write" {
		t.Fatalf("calls = %s, want status,force,status,status,write", got)
	}
}

func TestZtGatewayActivation_AdminEditingCountsAsPending(t *testing.T) {
	status := &activation.ECAdminActivation{
		OrgEditStatus:  "EDITS_CLEARED",
		AdminStatusMap: map[string]interface{}{"admin-1": "ADM_LOGGED_IN", "admin-2": "ADM_EDITING"},
	}
	if !ztGatewayHasPendingChanges(status) {
		t.Fatal("an admin in ADM_EDITING should count as pending")
	}
	loggedIn := &activation.ECAdminActivation{
		OrgEditStatus:  "EDITS_CLEARED",
		AdminStatusMap: map[string]interface{}{"admin-1": "ADM_LOGGED_IN"},
	}
	if ztGatewayHasPendingChanges(loggedIn) {
		t.Fatal("an admin who is only logged in should not count as pending")
	}
	if ztGatewayHasPendingChanges(nil) {
		t.Fatal("a nil status should not count as pending")
	}
}

func TestZtGatewayActivation_StatusErrorBlocksWrite(t *testing.T) {
	withShortZtGatewayActivationTimings(t)
	f := &fakeZtGatewayActivation{statusErr: errors.New("boom")}

	err := withZtGatewayWriteLock(context.Background(), f.client(), "delete", func() error {
		t.Fatal("write must not be called when the status check fails")
		return nil
	})
	if err == nil || !strings.Contains(err.Error(), "boom") {
		t.Fatalf("err = %v, want the status error", err)
	}
	if got := strings.Join(f.calls, ","); got != "status" {
		t.Fatalf("calls = %s, want status", got)
	}
}

func TestZtGatewayActivation_ForceErrorBlocksWrite(t *testing.T) {
	withShortZtGatewayActivationTimings(t)
	f := &fakeZtGatewayActivation{
		statuses: []*activation.ECAdminActivation{ztgwStatusPending},
		forceErr: errors.New("forbidden"),
	}

	err := withZtGatewayWriteLock(context.Background(), f.client(), "create", func() error {
		t.Fatal("write must not be called when the forced activation fails")
		return nil
	})
	if err == nil || !strings.Contains(err.Error(), "forbidden") {
		t.Fatalf("err = %v, want the activation error", err)
	}
}

func TestZtGatewayActivation_ActivationFailStatusBlocksWrite(t *testing.T) {
	withShortZtGatewayActivationTimings(t)
	f := &fakeZtGatewayActivation{
		statuses:  []*activation.ECAdminActivation{ztgwStatusPending},
		forceResp: &activation.ECAdminActivation{AdminActivateStatus: "ADM_ACTV_FAIL"},
	}

	err := withZtGatewayWriteLock(context.Background(), f.client(), "create", func() error {
		t.Fatal("write must not be called when activation reports ADM_ACTV_FAIL")
		return nil
	})
	if err == nil || !strings.Contains(err.Error(), "ADM_ACTV_FAIL") {
		t.Fatalf("err = %v, want an ADM_ACTV_FAIL error", err)
	}
}

func TestZtGatewayActivation_TimeoutBlocksWrite(t *testing.T) {
	withShortZtGatewayActivationTimings(t)
	f := &fakeZtGatewayActivation{
		statuses:  []*activation.ECAdminActivation{ztgwStatusPending},
		forceResp: ztgwActivationDone,
	}

	err := withZtGatewayWriteLock(context.Background(), f.client(), "update", func() error {
		t.Fatal("write must not be called while changes are still pending")
		return nil
	})
	if err == nil || !strings.Contains(err.Error(), "were not cleared") {
		t.Fatalf("err = %v, want a timeout error", err)
	}
	if strings.Count(strings.Join(f.calls, ","), "force") != 1 {
		t.Fatalf("forced activation should be sent exactly once, calls = %v", f.calls)
	}
}

func TestZtGatewayActivation_StatusLogOmitsAdminIdentifiers(t *testing.T) {
	status := &activation.ECAdminActivation{
		OrgEditStatus:  "EDITS_PRESENT",
		AdminStatusMap: map[string]interface{}{"someone@example.com": "ADM_EDITING"},
	}
	if got := describeZtGatewayActivationStatus(status); strings.Contains(got, "someone@example.com") {
		t.Fatalf("status summary leaks an admin identifier: %s", got)
	}
}

func TestZtGatewayActivation_ConcurrentWritesDoNotOverlap(t *testing.T) {
	withShortZtGatewayActivationTimings(t)

	var inFlight, maxInFlight int32
	var wg sync.WaitGroup
	for i := 0; i < 5; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			f := &fakeZtGatewayActivation{statuses: []*activation.ECAdminActivation{ztgwStatusCleared}}
			err := withZtGatewayWriteLock(context.Background(), f.client(), "create", func() error {
				n := atomic.AddInt32(&inFlight, 1)
				for {
					m := atomic.LoadInt32(&maxInFlight)
					if n <= m || atomic.CompareAndSwapInt32(&maxInFlight, m, n) {
						break
					}
				}
				time.Sleep(5 * time.Millisecond)
				atomic.AddInt32(&inFlight, -1)
				return nil
			})
			if err != nil {
				t.Errorf("unexpected error: %v", err)
			}
		}()
	}
	wg.Wait()
	if maxInFlight != 1 {
		t.Fatalf("max concurrent gateway writes = %d, want 1", maxInFlight)
	}
}

// A cached activation status can be up to the cache TTL old, so the pre-write check and the
// poll after a forced activation must both read the live status.
func TestZtGatewayActivation_StatusReadsBypassCache(t *testing.T) {
	withShortZtGatewayActivationTimings(t)
	f := &fakeZtGatewayActivation{
		statuses:  []*activation.ECAdminActivation{ztgwStatusPending, ztgwStatusPending, ztgwStatusCleared},
		forceResp: ztgwActivationDone,
	}

	err := withZtGatewayWriteLock(context.Background(), f.client(), "create", func() error { return nil })
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if f.statusReads != 3 {
		t.Fatalf("status reads = %d, want 3", f.statusReads)
	}
	if f.cachedStatusReads != 0 {
		t.Fatalf("%d of %d status reads could be served from cache, want none", f.cachedStatusReads, f.statusReads)
	}
}

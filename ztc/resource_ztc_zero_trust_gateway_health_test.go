package ztc

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/zscaler/zscaler-sdk-go/v3/cache"
	ztgateway "github.com/zscaler/zscaler-sdk-go/v3/zscaler/ztw/services/zt_gateway"
)

// fakeZtGatewayReads returns the given gateways in order (repeating the last one) and
// counts the reads.
type fakeZtGatewayReads struct {
	gateways []*ztgateway.ZtGateway
	err      error
	reads    int
	// cachedReads counts reads that could be served from the SDK cache.
	cachedReads int
}

func (f *fakeZtGatewayReads) get(ctx context.Context, gatewayID int) (*ztgateway.ZtGateway, error) {
	f.reads++
	if !cache.FreshCacheFromContext(ctx) {
		f.cachedReads++
	}
	if f.err != nil {
		return nil, f.err
	}
	i := f.reads - 1
	if i >= len(f.gateways) {
		i = len(f.gateways) - 1
	}
	return f.gateways[i], nil
}

func withShortZtGatewayReadyPollInterval(t *testing.T) {
	t.Helper()
	old := ztGatewayReadyPollInterval
	ztGatewayReadyPollInterval = 5 * time.Millisecond
	t.Cleanup(func() { ztGatewayReadyPollInterval = old })
}

var (
	ztgwAWSProvisioning = &ztgateway.ZtGateway{Platform: "AWS", HealthStatus: "NOT_AVAILABLE", EndpointServiceName: "NOT_AVAILABLE"}
	ztgwAWSReady        = &ztgateway.ZtGateway{Platform: "AWS", HealthStatus: "HEALTHY", EndpointServiceName: "com.amazonaws.vpce.us-east-1.vpce-svc-0123456789abcdef0"}
	ztgwGCPReady        = &ztgateway.ZtGateway{Platform: "GCP", HealthStatus: "HEALTHY", InterceptDeploymentGroup: "projects/p/locations/global/interceptDeploymentGroups/g"}
)

func TestZtGatewayHealth_ReadyOnFirstRead(t *testing.T) {
	withShortZtGatewayReadyPollInterval(t)
	f := &fakeZtGatewayReads{gateways: []*ztgateway.ZtGateway{ztgwAWSReady}}

	if err := waitForZtGatewayReady(context.Background(), f.get, 1); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if f.reads != 1 {
		t.Fatalf("reads = %d, want 1", f.reads)
	}
}

func TestZtGatewayHealth_WaitsUntilReady(t *testing.T) {
	withShortZtGatewayReadyPollInterval(t)
	f := &fakeZtGatewayReads{gateways: []*ztgateway.ZtGateway{ztgwAWSProvisioning, ztgwAWSProvisioning, ztgwAWSReady}}

	if err := waitForZtGatewayReady(context.Background(), f.get, 1); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if f.reads != 3 {
		t.Fatalf("reads = %d, want 3", f.reads)
	}
	// A cached read would return the first status for the whole cache TTL.
	if f.cachedReads != 0 {
		t.Fatalf("%d of %d reads could be served from cache, want none", f.cachedReads, f.reads)
	}
}

func TestZtGatewayHealth_ReadyCheck(t *testing.T) {
	cases := []struct {
		name string
		gw   *ztgateway.ZtGateway
		want bool
	}{
		{"nil", nil, false},
		{"aws provisioning", ztgwAWSProvisioning, false},
		{"aws healthy without endpoint service", &ztgateway.ZtGateway{Platform: "AWS", HealthStatus: "HEALTHY", EndpointServiceName: "NOT_AVAILABLE"}, false},
		{"aws healthy with empty endpoint service", &ztgateway.ZtGateway{Platform: "AWS", HealthStatus: "HEALTHY"}, false},
		{"aws unhealthy with endpoint service", &ztgateway.ZtGateway{Platform: "AWS", HealthStatus: "UNHEALTHY", EndpointServiceName: ztgwAWSReady.EndpointServiceName}, false},
		{"aws ready", ztgwAWSReady, true},
		{"aws ready, lowercase values", &ztgateway.ZtGateway{Platform: "aws", HealthStatus: "healthy", EndpointServiceName: ztgwAWSReady.EndpointServiceName}, true},
		{"gcp healthy with only an endpoint service", &ztgateway.ZtGateway{Platform: "GCP", HealthStatus: "HEALTHY", EndpointServiceName: "x"}, false},
		{"gcp ready", ztgwGCPReady, true},
	}
	for _, c := range cases {
		if got := ztGatewayIsReady(c.gw); got != c.want {
			t.Errorf("%s: ztGatewayIsReady = %v, want %v", c.name, got, c.want)
		}
	}
}

func TestZtGatewayHealth_ReadErrorStopsWait(t *testing.T) {
	withShortZtGatewayReadyPollInterval(t)
	f := &fakeZtGatewayReads{err: errors.New("boom")}

	err := waitForZtGatewayReady(context.Background(), f.get, 1)
	if err == nil || !strings.Contains(err.Error(), "boom") {
		t.Fatalf("err = %v, want the read error", err)
	}
	if f.reads != 1 {
		t.Fatalf("reads = %d, want 1", f.reads)
	}
}

func TestZtGatewayHealth_TimeoutReportsLastStatus(t *testing.T) {
	withShortZtGatewayReadyPollInterval(t)
	f := &fakeZtGatewayReads{gateways: []*ztgateway.ZtGateway{ztgwAWSProvisioning}}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Millisecond)
	defer cancel()
	err := waitForZtGatewayReady(ctx, f.get, 1)
	if err == nil {
		t.Fatal("expected a timeout error")
	}
	for _, want := range []string{"wasn't ready within 30m0s", "tainted", "healthStatus=NOT_AVAILABLE"} {
		if !strings.Contains(err.Error(), want) {
			t.Fatalf("err = %v, want it to mention %q", err, want)
		}
	}
}

func TestZtGatewayHealth_CancelStopsWait(t *testing.T) {
	withShortZtGatewayReadyPollInterval(t)
	f := &fakeZtGatewayReads{gateways: []*ztgateway.ZtGateway{ztgwAWSProvisioning}}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	err := waitForZtGatewayReady(ctx, f.get, 1)
	if err == nil || !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v, want context.Canceled", err)
	}
}

// TestZtGatewayHealth_NoUserTimeouts checks that create has a fixed deadline and the resource
// offers no timeouts block: Create is registered as CreateWithoutTimeout, so the plugin SDK
// applies no deadline of its own, and no Timeouts are declared.
func TestZtGatewayHealth_NoUserTimeouts(t *testing.T) {
	r := resourceZeroTrustGateway()
	if r.Timeouts != nil {
		t.Errorf("resource declares Timeouts %+v; it must not offer a timeouts block", r.Timeouts)
	}
	if _, ok := r.CoreConfigSchema().BlockTypes["timeouts"]; ok {
		t.Error("resource schema has a timeouts block")
	}
	if r.CreateContext != nil || r.CreateWithoutTimeout == nil {
		t.Error("create must be registered as CreateWithoutTimeout so the fixed create deadline applies")
	}
	if ztGatewayCreateTimeout != 30*time.Minute {
		t.Errorf("ztGatewayCreateTimeout = %s, want 30m", ztGatewayCreateTimeout)
	}
}

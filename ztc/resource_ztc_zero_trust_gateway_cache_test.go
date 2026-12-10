package ztc

import (
	"context"
	"reflect"
	"runtime"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/zscaler/zscaler-sdk-go/v3/cache"
)

type ztGatewayCacheTestKey struct{}

// TestZtGatewayCache_OperationsSkipCache checks that the wrappers hand the operation a
// context that skips the SDK response cache, and keep the caller's context values.
func TestZtGatewayCache_OperationsSkipCache(t *testing.T) {
	parent := context.WithValue(context.Background(), ztGatewayCacheTestKey{}, "kept")
	if cache.FreshCacheFromContext(parent) {
		t.Fatal("test setup: parent context already skips the cache")
	}

	var crudCtx context.Context
	crud := ztGatewaySkipCache(func(ctx context.Context, _ *schema.ResourceData, _ interface{}) diag.Diagnostics {
		crudCtx = ctx
		return nil
	})
	_ = crud(parent, nil, nil)

	var importCtx context.Context
	importer := ztGatewaySkipCacheImport(func(ctx context.Context, d *schema.ResourceData, _ interface{}) ([]*schema.ResourceData, error) {
		importCtx = ctx
		return []*schema.ResourceData{d}, nil
	})
	_, _ = importer(parent, nil, nil)

	for name, ctx := range map[string]context.Context{"create/read/update/delete": crudCtx, "import": importCtx} {
		if ctx == nil {
			t.Fatalf("%s: operation was not called", name)
		}
		if !cache.FreshCacheFromContext(ctx) {
			t.Errorf("%s: context does not skip the cache", name)
		}
		if got := ctx.Value(ztGatewayCacheTestKey{}); got != "kept" {
			t.Errorf("%s: caller's context value = %v, want kept", name, got)
		}
	}
}

// TestZtGatewayCache_AllOperationsWrapped checks that every operation of the resource,
// import included, is registered through the cache-skipping wrappers.
func TestZtGatewayCache_AllOperationsWrapped(t *testing.T) {
	r := resourceZeroTrustGateway()
	if r.Importer == nil {
		t.Fatal("resource has no importer")
	}

	ops := map[string]interface{}{
		"create": r.CreateWithoutTimeout,
		"read":   r.ReadContext,
		"update": r.UpdateContext,
		"delete": r.DeleteContext,
		"import": r.Importer.StateContext,
	}
	for name, fn := range ops {
		if reflect.ValueOf(fn).IsNil() {
			t.Errorf("%s: not set", name)
			continue
		}
		fnName := runtime.FuncForPC(reflect.ValueOf(fn).Pointer()).Name()
		want := ".ztGatewaySkipCache."
		if name == "import" {
			want = ".ztGatewaySkipCacheImport."
		}
		if !strings.Contains(fnName, want) {
			t.Errorf("%s: registered as %s, want it wrapped by %s", name, fnName, strings.Trim(want, "."))
		}
	}
}

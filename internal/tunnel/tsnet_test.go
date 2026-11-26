package tunnel

import (
	"errors"
	"testing"
)

// The two builds of this package must agree on their exported surface, because
// callers in the dashboard handler are compiled once against both. This test
// runs under whichever build is active and pins the invariant that matters:
// the availability flag matches the actual capability, and the stubs fail
// loudly instead of pretending to work.
//
// A tsnet build that reports "not available" would present a working node as
// missing; a stub build that reports "available" would offer a Start button
// whose only outcome is an error. Neither is caught by a compile error, which
// is why it is pinned here.

func TestEmbeddedTailscaleAvailabilityMatchesBuild(t *testing.T) {
	// The tag is a compile-time fact, so the only way to observe it is the
	// symbol the file that exists under that tag defines.
	const builtWithTsnet = embeddedTailscaleBuildTag
	if EmbeddedTailscaleAvailable() != builtWithTsnet {
		t.Fatalf("EmbeddedTailscaleAvailable() = %v, build tag says %v",
			EmbeddedTailscaleAvailable(), builtWithTsnet)
	}
}

func TestEmbeddedFunnelURLIsEmptyWhenIdle(t *testing.T) {
	if got := EmbeddedFunnelURL(); got != "" {
		t.Fatalf("EmbeddedFunnelURL() = %q with no node started, want empty", got)
	}
}

func TestStopEmbeddedFunnelIsSafeWhenIdle(t *testing.T) {
	// Called twice on purpose: the handler calls it on every disable, and a
	// second call on a stopped node must not panic.
	StopEmbeddedFunnel()
	StopEmbeddedFunnel()
}

func TestEmbeddedFunnelNotEnabledSentinelExists(t *testing.T) {
	if ErrEmbeddedFunnelNotEnabled == nil {
		t.Fatal("ErrEmbeddedFunnelNotEnabled is nil; the handler compares against it")
	}
	if ErrEmbeddedFunnelNotEnabled.Error() == "" {
		t.Fatal("ErrEmbeddedFunnelNotEnabled has no message")
	}
}

// The refusal the control plane actually returns is not the wording the CLI
// path produces, and matching only "not enabled" sent an operator a generic 400
// for a condition they fix in one place in the admin console. Pinned from the
// real response measured on a tailnet.
func TestIsFunnelRefusal(t *testing.T) {
	tests := []struct {
		name string
		err  error
		want bool
	}{
		{
			name: "missing node attribute, the measured response",
			err:  errors.New(`listen funnel: Funnel not available; "funnel" node attribute not set. See https://tailscale.com/s/no-funnel.`),
			want: true,
		},
		{
			name: "feature off for the tailnet",
			err:  errors.New("Funnel is not enabled on this tailnet"),
			want: true,
		},
		{
			name: "transport failure is not a refusal",
			err:  errors.New("dial tcp 1.2.3.4:443: i/o timeout"),
			want: false,
		},
		{
			name: "nil",
			err:  nil,
			want: false,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := isFunnelRefusal(tt.err); got != tt.want {
				t.Fatalf("isFunnelRefusal(%v) = %v, want %v", tt.err, got, tt.want)
			}
		})
	}
}

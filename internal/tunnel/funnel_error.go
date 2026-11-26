package tunnel

import "strings"

// isFunnelRefusal reports whether a ListenFunnel error is the tailnet refusing
// the feature rather than a transport failure.
//
// The control plane words this several ways depending on whether Funnel is off
// for the tailnet, off for this node, or missing the `funnel` node attribute
// from the policy file. All three are fixed in the same console, so all three
// have to reach the operator as the same actionable message.
//
// Untagged on purpose: this is string classification with no dependency on
// tsnet, so the test that pins it runs in both builds.
func isFunnelRefusal(err error) bool {
	if err == nil {
		return false
	}
	msg := strings.ToLower(err.Error())
	if !strings.Contains(msg, "funnel") {
		return false
	}
	return strings.Contains(msg, "not enabled") ||
		strings.Contains(msg, "not available") ||
		strings.Contains(msg, "node attribute") ||
		strings.Contains(msg, "s/no-funnel")
}

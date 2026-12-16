package shelf

import "testing"

func TestAppleNetworkCapabilities(t *testing.T) {
	for _, id := range []string{"port", "mas"} {
		s, ok := platformNetwork(id)
		if !ok || s.mirrorHint != "" || s.proxyHint != "" {
			t.Fatal(id)
		}
	}
	if _, ok := platformNetwork("apt"); ok {
		t.Fatal("foreign source")
	}
}

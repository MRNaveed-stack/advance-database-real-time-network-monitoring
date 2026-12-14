package collect

import (
	"net"
	"testing"
)

func TestInterfacesAreMeasuredAndHaveStableIdentity(t *testing.T) {
	items := Interfaces("linux-01")
	for _, item := range items {
		if item.InterfaceID != "linux-01-"+item.Name {
			t.Fatalf("unstable interface identity: %+v", item)
		}
		if item.State != "up" && item.State != "down" {
			t.Fatalf("unexpected interface state %q", item.State)
		}
		if item.UpdatedAt.IsZero() || item.Schema != 1 {
			t.Fatalf("interface lacks measurement time or schema: %+v", item)
		}
	}
}

func TestInterfaceCIDRFilterMatchesOnlyHostOnlySubnet(t *testing.T) {
	_, allowedNetwork, err := net.ParseCIDR("192.168.56.1/32")
	if err != nil {
		t.Fatal(err)
	}
	allowed := []*net.IPNet{allowedNetwork}
	if !matchesAnyCIDR(net.ParseIP("192.168.56.1"), allowed) {
		t.Fatal("host-only address should match the allowlist")
	}
	if matchesAnyCIDR(net.ParseIP("192.168.1.20"), allowed) {
		t.Fatal("unlisted interface address must not match")
	}
}

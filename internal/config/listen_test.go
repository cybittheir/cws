package config

import (
	"reflect"
	"testing"
)

func TestListenAddressesAddsAdminLoopbackListeners(t *testing.T) {
	c := Defaults()
	c.Server.Address = "192.0.2.10"
	c.Server.PublicPort = 8080
	c.Server.AdminHosts = []string{"localhost", "127.0.0.1", "::1"}

	primary, extras := c.ListenAddresses()

	if primary != "192.0.2.10:8080" {
		t.Fatalf("primary = %q, want 192.0.2.10:8080", primary)
	}

	want := []string{"127.0.0.1:8080", "[::1]:8080"}
	if !reflect.DeepEqual(extras, want) {
		t.Fatalf("extras = %#v, want %#v", extras, want)
	}
}

func TestListenAddressesSkipsPrimaryDuplicate(t *testing.T) {
	c := Defaults()
	c.Server.Address = "127.0.0.1"
	c.Server.PublicPort = 8080
	c.Server.AdminHosts = []string{"localhost", "127.0.0.1", "::1"}

	primary, extras := c.ListenAddresses()

	if primary != "127.0.0.1:8080" {
		t.Fatalf("primary = %q, want 127.0.0.1:8080", primary)
	}

	want := []string{"[::1]:8080"}
	if !reflect.DeepEqual(extras, want) {
		t.Fatalf("extras = %#v, want %#v", extras, want)
	}
}

func TestListenAddressesWildcardNeedsNoExtras(t *testing.T) {
	for _, address := range []string{"0.0.0.0:8080", ":8080", "[::]:8080", ""} {
		c := Defaults()
		c.Server.Address = address
		c.Server.PublicPort = 8080

		primary, extras := c.ListenAddresses()
		if len(extras) != 0 {
			t.Errorf("address %q: extras = %#v, want none", address, extras)
		}

		wantPrimary := address
		if wantPrimary == "" {
			wantPrimary = ":8080"
		}
		if primary != wantPrimary {
			t.Errorf("address %q: primary = %q, want %q", address, primary, wantPrimary)
		}
	}
}

func TestListenAddressesUsesPublicPort(t *testing.T) {
	c := Defaults()
	c.Server.Address = "192.0.2.10"
	c.Server.PublicPort = 9090
	c.Server.AdminHosts = []string{"10.0.0.5", "192.0.2.10"}

	primary, extras := c.ListenAddresses()

	if primary != "192.0.2.10:9090" {
		t.Fatalf("primary = %q, want 192.0.2.10:9090", primary)
	}

	want := []string{"10.0.0.5:9090"}
	if !reflect.DeepEqual(extras, want) {
		t.Fatalf("extras = %#v, want %#v", extras, want)
	}
}

func TestListenAddressesExplicitPortWins(t *testing.T) {
	c := Defaults()
	c.Server.Address = "192.0.2.10:9091"
	c.Server.PublicPort = 8080
	c.Server.AdminHosts = []string{"127.0.0.1"}

	primary, extras := c.ListenAddresses()

	if primary != "192.0.2.10:9091" {
		t.Fatalf("primary = %q, want 192.0.2.10:9091", primary)
	}

	want := []string{"127.0.0.1:9091"}
	if !reflect.DeepEqual(extras, want) {
		t.Fatalf("extras = %#v, want %#v", extras, want)
	}
}

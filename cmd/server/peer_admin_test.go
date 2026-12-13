package main

import "testing"

func TestPeerAdminScopesAndProfiles(t *testing.T) {
	for _, args := range [][]string{
		{"grant", "device"},
		{"grant", "device", "--read-only", "--mode"},
		{"grant", "device", "--access", "all"},
		{"list", "--profile="},
		{"revoke", "device", "--profile", "a", "--profile", "b"},
		{"inbox-add", "Missing"},
		{"list", "--mode"},
		{"revoke", "device", "extra"},
	} {
		if _, err := parseAdmin(args); err == nil {
			t.Fatal("accepted ambiguous command", args)
		}
	}
	opts, err := parseAdmin([]string{"grant", "device", "--mode", "--inbox", "one", "--inbox", "two", "--rename", "one", "--access", "one=sender", "--profile", "private"})
	if err != nil {
		t.Fatal(err)
	}
	g := opts.req.Grant
	if !g.Mode || g.Device != "device" || len(g.Inboxes) != 2 || len(g.Rename) != 1 || len(g.Access) != 1 || g.Access[0].Sender != "sender" || opts.profile != "private" {
		t.Fatal(opts)
	}
}

package main

import "testing"

func TestSkydivePolicyIndependent(t *testing.T) {
	f := mailSetup(t)
	for _, locked := range []bool{false, true, false} {
		p := policy{Free: limits{5, -1, 1}, Member: unlimitedPro(), SkydiveProOnly: locked}
		mailRequest(t, f.admin, "POST", "/api/policy", p, 204)
		a, err := f.g.biz.view("skytester")
		if err != nil || a.SkydiveProOnly != locked || a.FullscreenProOnly || a.FileUploadProOnly || a.PrivacyProOnly {
			t.Fatalf("unexpected policy (locked=%v, err=%v)", locked, err)
		}
	}
}

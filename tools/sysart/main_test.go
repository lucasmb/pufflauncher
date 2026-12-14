package main

import "testing"

func TestAllowed(t *testing.T) {
	for lic, ok := range map[string]bool{"Public domain": true, "PD-textlogo": true, "CC0": true, "CC BY 4.0": true,
		"CC BY-SA 3.0": true, "CC BY-SA 3.0 de": true, "CC BY-NC-SA 4.0": false, "CC BY-ND 4.0": false, "GFDL": false, "": false, "Fair use": false} {
		if (allowed(lic) == nil) != ok {
			t.Errorf("%q: allowed %v, want %v", lic, !ok, ok)
		}
	}
}

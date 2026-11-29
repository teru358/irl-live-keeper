package main

import "testing"

func TestClassify(t *testing.T) {
	for name, c := range map[string]struct{ text, want string }{
		"mit":          {"MIT License\n\nPermission is hereby granted,\nfree of charge, to any person", "MIT"},
		"apache":       {"Apache License\nVersion 2.0, January 2004", "Apache-2.0"},
		"mpl":          {"Mozilla Public License, version 2.0", "MPL-2.0"},
		"isc":          {"Permission to use, copy, modify, and/or distribute this software for any purpose with or without fee is hereby granted", "ISC"},
		"bsd3":         {"Redistribution and use in source and binary forms, with or without modification, are permitted\nNeither the name of the copyright holder", "BSD-3-Clause"},
		"bsd2":         {"Redistribution and use in source and binary forms, with or without modification, are permitted", "BSD-2-Clause"},
		"gpl":          {"GNU GENERAL PUBLIC LICENSE Version 3", "GPL (copyleft)"},
		"lgpl":         {"GNU Lesser General Public License", "LGPL (copyleft)"},
		"agpl":         {"GNU AFFERO GENERAL PUBLIC LICENSE", "AGPL-3.0 (copyleft)"},
		"mplsecondary": {"Mozilla Public License Version 2.0 ... Secondary License means either the GNU General Public License, Version 2.0, the GNU Lesser General Public License", "MPL-2.0"},
		"other":        {"do what you want", "UNKNOWN"},
	} {
		if got := classify(c.text); got != c.want {
			t.Errorf("%s: %q != %q", name, got, c.want)
		}
	}
	if !copyleft(classify("GNU Lesser General Public License")) || copyleft("MIT") {
		t.Error("copyleft")
	}
}

func TestLicenseFileName(t *testing.T) {
	for name, want := range map[string]bool{
		"LICENSE": true, "LICENSE.md": true, "LICENSE.txt": true, "License": true, "COPYING": true, "LICENSE-MIT": true, "LICENSE.BSD": true, "LICENSE.MPL-2.0": true, "license_test.go": false,
		"NOTICE": true, "PATENTS": true, "README.md": false, "main.go": false, "licenses.go": false, "go.mod": false,
	} {
		if got := licenseFileName(name); got != want {
			t.Errorf("%s: %v", name, got)
		}
	}
}

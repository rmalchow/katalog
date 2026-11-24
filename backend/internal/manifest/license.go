package manifest

import (
	_ "embed"
	"strings"
	"sync"
)

//go:embed spdx-licenses.txt
var spdxLicenses string

var licenseIndex = sync.OnceValue(func() map[string]string {
	m := map[string]string{}
	for _, l := range strings.Split(spdxLicenses, "\n") {
		if l = strings.TrimSpace(l); l != "" && !strings.HasPrefix(l, "#") {
			m[strings.ToLower(l)] = l
		}
	}
	return m
})

// knownLicense looks id up in the embedded SPDX list. canonical is the list's spelling ("" when
// unknown); exact reports whether id already is that spelling.
func knownLicense(id string) (canonical string, exact bool) {
	canonical = licenseIndex()[strings.ToLower(id)]
	return canonical, canonical == id
}

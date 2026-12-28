package list

import (
	"fmt"
	"regexp"
	"slices"
	"strconv"
)

var versionForm = regexp.MustCompile(`\Av(0|[1-9][0-9]{0,8})\.(0|[1-9][0-9]{0,8})\.(0|[1-9][0-9]{0,8})(?:-(alpha|beta|rc)\.([1-9][0-9]{0,8}))?\z`)

func CheckVersion(version string) error {
	if !versionForm.MatchString(version) {
		return fmt.Errorf("%q is not a version such as v1.1.0 or v1.1.0-beta.1", version)
	}
	return nil
}

func compareVersions(a, b string) int {
	return slices.Compare(versionParts(a), versionParts(b))
}

func versionParts(version string) []int {
	found := versionForm.FindStringSubmatch(version)
	if found == nil {
		return nil
	}
	number := func(text string) int {
		n, _ := strconv.Atoi(text)
		return n
	}
	stage := slices.Index([]string{"alpha", "beta", "rc", ""}, found[4])
	return []int{number(found[1]), number(found[2]), number(found[3]), stage, number(found[5])}
}

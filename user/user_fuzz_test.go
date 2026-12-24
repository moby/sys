package user_test

import (
	"strings"
	"testing"

	"github.com/moby/sys/user"
)

func FuzzParsePasswdFilter(f *testing.F) {
	f.Add("")
	f.Add("root:x:0:0:root:/root:/bin/sh\n")

	f.Fuzz(func(t *testing.T, passwd string) {
		_, _ = user.ParsePasswdFilter(strings.NewReader(passwd), nil)
	})
}

func FuzzGetAdditionalGroups(f *testing.F) {
	f.Add("", "")
	f.Add("root", "root:x:0:root\n")

	f.Fuzz(func(t *testing.T, name, group string) {
		_, _ = user.GetAdditionalGroups([]string{name}, strings.NewReader(group))
	})
}

func FuzzGetExecUser(f *testing.F) {
	f.Add("", "", "")
	f.Add("root", "root:x:0:0:root:/root:/bin/sh\n", "root:x:0:\n")

	f.Fuzz(func(t *testing.T, name, passwd, group string) {
		_, _ = user.GetExecUser(name, nil, strings.NewReader(passwd), strings.NewReader(group))
	})
}

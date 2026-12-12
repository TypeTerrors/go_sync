package pathguard

import "testing"

func TestDevicePath(t *testing.T) {
	mounts := `17 2 8:1 /work/shop\040folder /project rw - ext4 /dev/test rw
170 2 8:1 /work/shop\040folder/nested /archive\040view rw - ext4 /dev/test rw
88 2 8:1 /work/dir\134literal /other rw - ext4 /dev/test rw
101 malformed`
	for _, c := range []struct {
		id         uint64
		name, want string
	}{
		{17, "/project/nested", "/work/shop folder/nested"},
		{170, "/archive view", "/work/shop folder/nested"},
		{88, "/other/tmp", `/work/dir\literal/tmp`},
		{17, "/project-new", ""},
		{101, "/malformed", ""},
		{99, "/unknown", ""},
	} {
		got, err := devicePath(mounts, c.id, c.name)
		if got != c.want || (err != nil) != (c.want == "") {
			t.Errorf("mount %d, %s = %q, %v", c.id, c.name, got, err)
		}
	}
}

package version

import "testing"

func TestReleaseAndDevelopmentIdentity(t *testing.T) {
	const sha = "1234567890abcdef1234567890abcdef12345678"
	for _, tc := range []struct {
		name, tag, commit string
		build             buildIdentity
		want, revision    string
	}{
		{"release", "v_123456.6b0cfffc", sha, buildIdentity{}, "v_123456.6b0cfffc", sha},
		{"plain source", "dev", "", buildIdentity{revision: sha}, "dev-123456", sha},
		{"modified source", "dev", "", buildIdentity{revision: sha, modified: true}, "dev-123456-dirty", sha},
		{"source archive", "dev", "", buildIdentity{}, "dev", "unknown"},
		{"explicit development commit", "dev", sha, buildIdentity{}, "dev-123456", sha},
		{"empty tag", "", "", buildIdentity{}, "dev", "unknown"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := label(tc.tag, tc.commit, tc.build); got != tc.want {
				t.Fatalf("label = %q, want %q", got, tc.want)
			}
			if got := revision(tc.commit, tc.build); got != tc.revision {
				t.Fatalf("revision = %q, want %q", got, tc.revision)
			}
		})
	}
}

package buildinfo

import "testing"

const dev = "dev"

func TestResolve(t *testing.T) {
	cases := []struct{ name, stamped, module, want string }{
		{"stamp wins", "v1.2.3", "v1.2.0", "v1.2.3"},
		{"go install tag", dev, "v0.1.0", "v0.1.0"},
		{"local build", dev, "(devel)", dev},
		{"nothing known", "", "", dev},
	}

	for _, c := range cases {
		if got := resolve(c.stamped, c.module); got != c.want {
			t.Errorf("%s: resolve(%q, %q) = %q, want %q", c.name, c.stamped, c.module, got, c.want)
		}
	}
}

func TestResolvedPrefersTheStampedVersion(t *testing.T) {
	old := Version

	t.Cleanup(func() { Version = old })

	Version = "v9.9.9"
	if got := Resolved(); got != "v9.9.9" {
		t.Errorf("Resolved() = %q, want the stamped version", got)
	}

	Version = dev
	if got := Resolved(); got == "" {
		t.Error("Resolved() is empty for an unstamped build")
	}
}

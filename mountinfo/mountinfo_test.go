//go:build !windows

package mountinfo

import "testing"

func TestGetMounts(t *testing.T) {
	mounts, err := GetMounts(nil)
	if err != nil {
		t.Fatal(err)
	}

	if len(mounts) < 2 {
		t.Fatalf("should have at least two mounts, got %d: %+v", len(mounts), mounts)
	}
}

func TestGetMountsFilter(t *testing.T) {
	tests := []struct {
		name string
		skip bool
		stop bool
	}{
		{
			name: "include and continue",
		},
		{
			name: "skip and continue",
			skip: true,
		},
		{
			name: "include and stop",
			stop: true,
		},
		{
			name: "skip and stop",
			skip: true,
			stop: true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			calls := 0
			mounts, err := GetMounts(func(*Info) (bool, bool) {
				calls++
				return tc.skip, tc.stop
			})
			if err != nil {
				t.Fatal(err)
			}

			// GetMounts reads the live mount table, which may change between
			// calls. Verify that enumeration continues beyond the first mount
			// instead of comparing against a separate snapshot.
			if tc.stop {
				if calls != 1 {
					t.Errorf("expected 1 filter invocation, got %d", calls)
				}
			} else if calls < 2 {
				t.Errorf("expected at least 2 filter invocations, got %d", calls)
			}

			want := calls
			if tc.skip {
				want = 0
			}
			if len(mounts) != want {
				t.Errorf("expected %d mounts, got %d", want, len(mounts))
			}
		})
	}
}

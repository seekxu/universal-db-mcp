package daemon

import "testing"

func TestStripBackgroundFlag(t *testing.T) {
	cases := [][]string{
		{"--transport", "http", "--background", "--addr", "127.0.0.1:18765"},
		{"--transport", "http", "-background", "--addr", "127.0.0.1:18765"},
		{"--transport", "http", "--background=true", "--addr", "127.0.0.1:18765"},
	}
	want := []string{"--transport", "http", "--addr", "127.0.0.1:18765"}
	for _, in := range cases {
		got := stripBackgroundFlag(in)
		if len(got) != len(want) {
			t.Fatalf("stripBackgroundFlag(%v) = %v, want %v", in, got, want)
		}
		for i := range want {
			if got[i] != want[i] {
				t.Fatalf("stripBackgroundFlag(%v) = %v, want %v", in, got, want)
			}
		}
	}
	// 不应误删其他参数。
	keep := []string{"--transport", "http", "--addr", "127.0.0.1:18765"}
	if got := stripBackgroundFlag(keep); len(got) != len(keep) {
		t.Fatalf("unexpected removal: %v", got)
	}
}

func TestIsChildDefault(t *testing.T) {
	if IsChild() {
		t.Fatal("IsChild should be false when env var is unset")
	}
	t.Setenv(ChildEnvKey, "1")
	if !IsChild() {
		t.Fatal("IsChild should be true when env var is 1")
	}
}

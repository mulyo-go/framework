package gbr

import (
	"strings"
	"testing"
)

func TestWave2PreprocessorDirectives(t *testing.T) {
	src := `<script @nonce></script>
@error('email')<span>{{ . }}</span>@enderror
@can('edit-post')<button>Edit</button>@endcan
@cannot('delete-post')<span>Locked</span>@endcannot`

	out := preprocessGbr(src)

	if !strings.Contains(out, `nonce="{{ .CSPNonce }}"`) {
		t.Fatalf("expected @nonce replacement, got:\n%s", out)
	}
	if !strings.Contains(out, `{{ with index .Errors "email" }}`) {
		t.Fatalf("expected @error replacement, got:\n%s", out)
	}
	if !strings.Contains(out, `{{ if and .Can (call .Can "edit-post") }}`) {
		t.Fatalf("expected @can replacement, got:\n%s", out)
	}
	if !strings.Contains(out, `{{ if not (and .Can (call .Can "delete-post")) }}`) {
		t.Fatalf("expected @cannot replacement, got:\n%s", out)
	}
}

package backlog

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCheckFileName(t *testing.T) {
	long128 := strings.Repeat("a", 128)
	cases := []struct {
		name    string
		in      string
		wantErr bool
	}{
		{"simple", "acs-implicit-tag-keeps-baseline", false},
		{"mixed case", "Acs.Implicit_Tag-1", false},
		{"uuid", "550e8400-e29b-41d4-a716-446655440000", false},
		{"128 chars", long128, false},
		{"129 chars", long128 + "a", true},
		{"empty", "", true},
		{"japanese", "日本語", true},
		{"space", "a b", true},
		{"slash", "a/b", true},
		{"backslash", `a\b`, true},
		{"leading dot", ".hidden", true},
		{"trailing dot", "name.", true},
		{"reserved CON", "CON", true},
		{"reserved lower nul", "nul", true},
		{"reserved with ext part", "com1.backup", true},
		{"reserved prefix only is ok", "console", false},
		{"lpt9", "LPT9", true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			err := CheckFileName(c.in)
			if !c.wantErr {
				assert.NoError(t, err)
				return
			}
			require.Error(t, err)
			assert.Equal(t, 2, CodeOf(err), "an invalid file_name is a usage error")
			if c.in != "" {
				assert.Contains(t, err.Error(), c.in, "the message names the offending value")
			}
		})
	}
}

func TestFileNameKeyAndRecordFileName(t *testing.T) {
	assert.Equal(t, "abc-def", FileNameKey("Abc-DEF"))
	assert.Equal(t, "Abc.json", RecordFileName("Abc"))
}

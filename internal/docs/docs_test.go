package docs

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSingleSourceDocsRender(t *testing.T) {
	all := List()
	assert.Len(t, all, 8)

	for _, d := range all {
		raw, err := Content(d.Name)
		require.NoError(t, err, "missing canonical doc %s", d.Name)
		assert.NotEmpty(t, raw)
	}

	htmlOut, err := RenderHTML("README")
	require.NoError(t, err)
	assert.Contains(t, htmlOut, "<h1")

	termOut, err := RenderTerminal("QUICKSTART", 80)
	require.NoError(t, err)
	assert.NotEmpty(t, termOut)

	_, err = Get("../secret")
	assert.Error(t, err)
}

package backlog

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestShardRel(t *testing.T) {
	rel, err := ShardRel("3824560E-F931-4EF4-B3A2-A8FB1E26AE7A")
	require.NoError(t, err)
	assert.Equal(t, "items/38/24/3824560e-f931-4ef4-b3a2-a8fb1e26ae7a.json", rel)

	_, err = ShardRel("not-a-uuid")
	assert.Error(t, err, "a value that is not a uuid has no shard")
}

func TestShardRelMatchesOracle(t *testing.T) {
	for n := 1; n <= 20; n++ {
		uuid := uuidN(n)
		rel, err := ShardRel(uuid)
		require.NoError(t, err)
		assert.Equal(t, shardRelOf(t, uuid), rel)
	}
}

func TestShardOK(t *testing.T) {
	uuid := uuidN(3)
	good := shardRelOf(t, uuid)
	got, ok := ShardOK(good)
	assert.True(t, ok)
	assert.Equal(t, uuid, got)

	_, ok = ShardOK("items/ff/ff/" + uuid + ".json")
	assert.False(t, ok, "a file outside its own shard is not a valid record location")

	_, ok = ShardOK("items/chunk-0000.json")
	assert.False(t, ok)
}

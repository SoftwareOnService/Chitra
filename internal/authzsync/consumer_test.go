package authzsync

import (
	"testing"

	dynamodbtypes "github.com/aws/aws-sdk-go-v2/service/dynamodb/types"
	streamtypes "github.com/aws/aws-sdk-go-v2/service/dynamodbstreams/types"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestConvertImageScalarTypes(t *testing.T) {
	image := map[string]streamtypes.AttributeValue{
		"s":    &streamtypes.AttributeValueMemberS{Value: "hello"},
		"n":    &streamtypes.AttributeValueMemberN{Value: "123.45"},
		"bool": &streamtypes.AttributeValueMemberBOOL{Value: true},
		"b":    &streamtypes.AttributeValueMemberB{Value: []byte{0x00, 0x01, 0xff}},
		"null": &streamtypes.AttributeValueMemberNULL{Value: true},
	}

	converted, err := convertImage(image)
	require.NoError(t, err)

	assert.Equal(t, map[string]dynamodbtypes.AttributeValue{
		"s":    &dynamodbtypes.AttributeValueMemberS{Value: "hello"},
		"n":    &dynamodbtypes.AttributeValueMemberN{Value: "123.45"},
		"bool": &dynamodbtypes.AttributeValueMemberBOOL{Value: true},
		"b":    &dynamodbtypes.AttributeValueMemberB{Value: []byte{0x00, 0x01, 0xff}},
		"null": &dynamodbtypes.AttributeValueMemberNULL{Value: true},
	}, converted)
}

func TestConvertImageSetTypes(t *testing.T) {
	image := map[string]streamtypes.AttributeValue{
		"ss": &streamtypes.AttributeValueMemberSS{Value: []string{"alpha", "beta"}},
		"ns": &streamtypes.AttributeValueMemberNS{Value: []string{"1", "2.5", "-3"}},
		"bs": &streamtypes.AttributeValueMemberBS{Value: [][]byte{[]byte("one"), []byte("two")}},
	}

	converted, err := convertImage(image)
	require.NoError(t, err)

	assert.Equal(t, map[string]dynamodbtypes.AttributeValue{
		"ss": &dynamodbtypes.AttributeValueMemberSS{Value: []string{"alpha", "beta"}},
		"ns": &dynamodbtypes.AttributeValueMemberNS{Value: []string{"1", "2.5", "-3"}},
		"bs": &dynamodbtypes.AttributeValueMemberBS{Value: [][]byte{[]byte("one"), []byte("two")}},
	}, converted)
}

func TestConvertImageList(t *testing.T) {
	image := map[string]streamtypes.AttributeValue{
		"l": &streamtypes.AttributeValueMemberL{Value: []streamtypes.AttributeValue{
			&streamtypes.AttributeValueMemberS{Value: "nested"},
			&streamtypes.AttributeValueMemberN{Value: "7"},
			&streamtypes.AttributeValueMemberBOOL{Value: false},
			&streamtypes.AttributeValueMemberNULL{Value: true},
			&streamtypes.AttributeValueMemberL{Value: []streamtypes.AttributeValue{
				&streamtypes.AttributeValueMemberB{Value: []byte{0x01}},
			}},
		}},
	}

	converted, err := convertImage(image)
	require.NoError(t, err)

	assert.Equal(t, map[string]dynamodbtypes.AttributeValue{
		"l": &dynamodbtypes.AttributeValueMemberL{Value: []dynamodbtypes.AttributeValue{
			&dynamodbtypes.AttributeValueMemberS{Value: "nested"},
			&dynamodbtypes.AttributeValueMemberN{Value: "7"},
			&dynamodbtypes.AttributeValueMemberBOOL{Value: false},
			&dynamodbtypes.AttributeValueMemberNULL{Value: true},
			&dynamodbtypes.AttributeValueMemberL{Value: []dynamodbtypes.AttributeValue{
				&dynamodbtypes.AttributeValueMemberB{Value: []byte{0x01}},
			}},
		}},
	}, converted)
}

func TestConvertImageMap(t *testing.T) {
	image := map[string]streamtypes.AttributeValue{
		"m": &streamtypes.AttributeValueMemberM{Value: map[string]streamtypes.AttributeValue{
			"title": &streamtypes.AttributeValueMemberS{Value: "example"},
			"count": &streamtypes.AttributeValueMemberN{Value: "3"},
			"nested": &streamtypes.AttributeValueMemberM{Value: map[string]streamtypes.AttributeValue{
				"enabled": &streamtypes.AttributeValueMemberBOOL{Value: true},
				"tags": &streamtypes.AttributeValueMemberSS{Value: []string{
					"a",
					"b",
				}},
			}},
		}},
	}

	converted, err := convertImage(image)
	require.NoError(t, err)

	assert.Equal(t, map[string]dynamodbtypes.AttributeValue{
		"m": &dynamodbtypes.AttributeValueMemberM{Value: map[string]dynamodbtypes.AttributeValue{
			"title": &dynamodbtypes.AttributeValueMemberS{Value: "example"},
			"count": &dynamodbtypes.AttributeValueMemberN{Value: "3"},
			"nested": &dynamodbtypes.AttributeValueMemberM{Value: map[string]dynamodbtypes.AttributeValue{
				"enabled": &dynamodbtypes.AttributeValueMemberBOOL{Value: true},
				"tags": &dynamodbtypes.AttributeValueMemberSS{Value: []string{
					"a",
					"b",
				}},
			}},
		}},
	}, converted)
}

func TestConvertImageAllTypesTogether(t *testing.T) {
	image := map[string]streamtypes.AttributeValue{
		"s":    &streamtypes.AttributeValueMemberS{Value: "value"},
		"n":    &streamtypes.AttributeValueMemberN{Value: "42"},
		"bool": &streamtypes.AttributeValueMemberBOOL{Value: true},
		"b":    &streamtypes.AttributeValueMemberB{Value: []byte("bytes")},
		"ss":   &streamtypes.AttributeValueMemberSS{Value: []string{"x"}},
		"ns":   &streamtypes.AttributeValueMemberNS{Value: []string{"1"}},
		"bs":   &streamtypes.AttributeValueMemberBS{Value: [][]byte{[]byte("y")}},
		"l":    &streamtypes.AttributeValueMemberL{Value: []streamtypes.AttributeValue{}},
		"m":    &streamtypes.AttributeValueMemberM{Value: map[string]streamtypes.AttributeValue{}},
		"null": &streamtypes.AttributeValueMemberNULL{Value: false},
	}

	converted, err := convertImage(image)
	require.NoError(t, err)
	require.Len(t, converted, len(image))

	assert.IsType(t, &dynamodbtypes.AttributeValueMemberS{}, converted["s"])
	assert.IsType(t, &dynamodbtypes.AttributeValueMemberN{}, converted["n"])
	assert.IsType(t, &dynamodbtypes.AttributeValueMemberBOOL{}, converted["bool"])
	assert.IsType(t, &dynamodbtypes.AttributeValueMemberB{}, converted["b"])
	assert.IsType(t, &dynamodbtypes.AttributeValueMemberSS{}, converted["ss"])
	assert.IsType(t, &dynamodbtypes.AttributeValueMemberNS{}, converted["ns"])
	assert.IsType(t, &dynamodbtypes.AttributeValueMemberBS{}, converted["bs"])
	assert.IsType(t, &dynamodbtypes.AttributeValueMemberL{}, converted["l"])
	assert.IsType(t, &dynamodbtypes.AttributeValueMemberM{}, converted["m"])
	assert.IsType(t, &dynamodbtypes.AttributeValueMemberNULL{}, converted["null"])
}

func TestConvertImageEmpty(t *testing.T) {
	converted, err := convertImage(map[string]streamtypes.AttributeValue{})
	require.NoError(t, err)
	require.NotNil(t, converted)
	assert.Empty(t, converted)
}

func TestConvertImageUnsupportedType(t *testing.T) {
	converted, err := convertImage(map[string]streamtypes.AttributeValue{
		"bad": nil,
	})

	require.Error(t, err)
	assert.Nil(t, converted)
	assert.ErrorContains(t, err, "attribute bad")
	assert.ErrorContains(t, err, "unsupported stream attribute type")
}

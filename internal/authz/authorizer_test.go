package authz

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestValidateID(t *testing.T) {
	assert.NoError(t, validateID("01ARZ3NDEKTSV4RRFFQ69G5FAV"))
	assert.NoError(t, validateID("local-user"))
	assert.Error(t, validateID(""))
	assert.Error(t, validateID("bad/id"))
	assert.Error(t, validateID("-leading-dash"))
}

func TestValidateChange(t *testing.T) {
	valid := RelationshipChange{
		OrgID:        "org-1",
		ResourceType: "folder",
		ResourceID:   "01ARZ3NDEKTSV4RRFFQ69G5FAV",
		Relation:     "viewer",
		SubjectType:  "team",
		SubjectID:    "01ARZ3NDEKTSV4RRFFQ69G5FAV",
		Grant:        true,
	}
	_, subjectType, _, subjectRelation, err := validateChange(valid)
	assert.NoError(t, err)
	assert.Equal(t, "team", subjectType)
	assert.Equal(t, "member", subjectRelation)

	invalid := valid
	invalid.Relation = "owner"
	_, _, _, _, err = validateChange(invalid)
	assert.ErrorIs(t, err, ErrInvalidRelation)

	invalid = valid
	invalid.ResourceType = "team"
	invalid.Relation = "member"
	invalid.SubjectType = "team"
	_, _, _, _, err = validateChange(invalid)
	assert.ErrorIs(t, err, ErrInvalidRelation)
}

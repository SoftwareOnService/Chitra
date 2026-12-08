package authz

import (
	"context"
	"errors"
	"fmt"
	"regexp"

	v1 "github.com/authzed/authzed-go/proto/authzed/api/v1"
	authzed "github.com/authzed/authzed-go/v1"
	"github.com/authzed/grpcutil"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

var (
	ErrDenied          = errors.New("permission denied")
	ErrInvalidRelation = errors.New("invalid relationship")
	ErrInvalidID       = errors.New("invalid object id")
)

var safeID = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_-]{0,127}$`)

type CheckRequest struct {
	OrgID        string
	UserID       string
	ResourceType string
	ResourceID   string
	Permission   string
	// ZedToken is retained for audit and future at-least-as-fresh reads. The
	// initial implementation uses fully consistent checks because a token on a
	// child does not necessarily cover changes to a parent folder or team.
	ZedToken string
}

type RelationshipChange struct {
	OrgID        string
	ResourceType string
	ResourceID   string
	Relation     string
	SubjectType  string
	SubjectID    string
	Grant        bool
}

type Authorizer interface {
	Check(ctx context.Context, request CheckRequest) error
	WriteRelationship(ctx context.Context, change RelationshipChange) (string, error)
	ReplaceParent(ctx context.Context, orgID, resourceType, resourceID, parentID string) (string, error)
	DeleteResourceRelationships(ctx context.Context, orgID, resourceType, resourceID string) (string, error)
	DeleteSubjectRelationships(ctx context.Context, orgID, subjectType, subjectID string) (string, error)
	WriteSchema(ctx context.Context, schema string) error
	Close() error
}

type SpiceDB struct {
	client *authzed.Client
}

func NewSpiceDB(endpoint, presharedKey string, plaintext bool) (*SpiceDB, error) {
	options := make([]grpc.DialOption, 0, 2)
	if plaintext {
		options = append(options,
			grpcutil.WithInsecureBearerToken(presharedKey),
			grpc.WithTransportCredentials(insecure.NewCredentials()),
		)
	} else {
		options = append(options,
			grpcutil.WithBearerToken(presharedKey),
			grpc.WithTransportCredentials(systemTLS()),
		)
	}

	client, err := authzed.NewClient(endpoint, options...)
	if err != nil {
		return nil, fmt.Errorf("create SpiceDB client: %w", err)
	}
	return &SpiceDB{client: client}, nil
}

func (s *SpiceDB) Check(ctx context.Context, request CheckRequest) error {
	if err := validateOrgID(request.OrgID); err != nil {
		return err
	}
	if err := validateID(request.UserID); err != nil {
		return err
	}
	if err := validateID(request.ResourceID); err != nil {
		return err
	}
	switch request.ResourceType {
	case "folder", "asset":
	case "team":
		if request.Permission != "manage" {
			return fmt.Errorf("unsupported team permission %q", request.Permission)
		}
	default:
		return fmt.Errorf("unsupported resource type %q", request.ResourceType)
	}

	response, err := s.client.CheckPermission(ctx, &v1.CheckPermissionRequest{
		Consistency: &v1.Consistency{
			Requirement: &v1.Consistency_FullyConsistent{FullyConsistent: true},
		},
		Resource: &v1.ObjectReference{
			ObjectType: request.ResourceType,
			ObjectId:   scopedID(request.OrgID, request.ResourceID),
		},
		Permission: request.Permission,
		Subject: &v1.SubjectReference{
			Object: &v1.ObjectReference{
				ObjectType: "user",
				ObjectId:   scopedID(request.OrgID, request.UserID),
			},
		},
	})
	if err != nil {
		return fmt.Errorf("check %s permission: %w", request.Permission, err)
	}
	if response.Permissionship != v1.CheckPermissionResponse_PERMISSIONSHIP_HAS_PERMISSION {
		return ErrDenied
	}
	return nil
}

func (s *SpiceDB) WriteRelationship(ctx context.Context, change RelationshipChange) (string, error) {
	resourceID, subjectType, subjectID, subjectRelation, err := validateChange(change)
	if err != nil {
		return "", err
	}

	operation := v1.RelationshipUpdate_OPERATION_TOUCH
	if !change.Grant {
		operation = v1.RelationshipUpdate_OPERATION_DELETE
	}
	response, err := s.client.WriteRelationships(ctx, &v1.WriteRelationshipsRequest{
		Updates: []*v1.RelationshipUpdate{
			{
				Operation: operation,
				Relationship: &v1.Relationship{
					Resource: &v1.ObjectReference{
						ObjectType: change.ResourceType,
						ObjectId:   resourceID,
					},
					Relation: change.Relation,
					Subject: &v1.SubjectReference{
						Object: &v1.ObjectReference{
							ObjectType: subjectType,
							ObjectId:   subjectID,
						},
						OptionalRelation: subjectRelation,
					},
				},
			},
		},
	})
	if err != nil {
		return "", fmt.Errorf("write relationship: %w", err)
	}
	if response.WrittenAt == nil {
		return "", nil
	}
	return response.WrittenAt.Token, nil
}

func (s *SpiceDB) ReplaceParent(ctx context.Context, orgID, resourceType, resourceID, parentID string) (string, error) {
	if err := validateOrgID(orgID); err != nil {
		return "", err
	}
	if err := validateID(resourceID); err != nil {
		return "", err
	}
	if parentID != "" {
		if err := validateID(parentID); err != nil {
			return "", err
		}
	}
	var relation, parentType string
	switch resourceType {
	case "folder":
		relation, parentType = "parent", "folder"
	case "asset":
		relation, parentType = "parent_folder", "folder"
	default:
		return "", fmt.Errorf("%w: parent resource type", ErrInvalidRelation)
	}

	scopedResourceID := scopedID(orgID, resourceID)
	// Remove every previous parent edge before writing the current one. This is
	// idempotent and also repairs relationships after a missed stream record.
	deleteResponse, err := s.client.DeleteRelationships(ctx, &v1.DeleteRelationshipsRequest{
		RelationshipFilter: &v1.RelationshipFilter{
			ResourceType:       resourceType,
			OptionalResourceId: scopedResourceID,
			OptionalRelation:   relation,
		},
	})
	if err != nil {
		return "", fmt.Errorf("delete old parent relationships: %w", err)
	}
	if parentID == "" {
		if deleteResponse.DeletedAt == nil {
			return "", nil
		}
		return deleteResponse.DeletedAt.Token, nil
	}

	writeResponse, err := s.client.WriteRelationships(ctx, &v1.WriteRelationshipsRequest{
		Updates: []*v1.RelationshipUpdate{
			{
				Operation: v1.RelationshipUpdate_OPERATION_TOUCH,
				Relationship: &v1.Relationship{
					Resource: &v1.ObjectReference{ObjectType: resourceType, ObjectId: scopedResourceID},
					Relation: relation,
					Subject: &v1.SubjectReference{
						Object: &v1.ObjectReference{ObjectType: parentType, ObjectId: scopedID(orgID, parentID)},
					},
				},
			},
		},
	})
	if err != nil {
		return "", fmt.Errorf("write parent relationship: %w", err)
	}
	if writeResponse.WrittenAt == nil {
		return "", nil
	}
	return writeResponse.WrittenAt.Token, nil
}

func (s *SpiceDB) DeleteResourceRelationships(ctx context.Context, orgID, resourceType, resourceID string) (string, error) {
	if resourceType != "folder" && resourceType != "asset" && resourceType != "team" {
		return "", fmt.Errorf("%w: resource type", ErrInvalidRelation)
	}
	if err := validateOrgID(orgID); err != nil {
		return "", err
	}
	if err := validateID(resourceID); err != nil {
		return "", err
	}
	response, err := s.client.DeleteRelationships(ctx, &v1.DeleteRelationshipsRequest{
		RelationshipFilter: &v1.RelationshipFilter{
			ResourceType:       resourceType,
			OptionalResourceId: scopedID(orgID, resourceID),
		},
	})
	if err != nil {
		return "", fmt.Errorf("delete resource relationships: %w", err)
	}
	if response.DeletedAt == nil {
		return "", nil
	}
	return response.DeletedAt.Token, nil
}

func (s *SpiceDB) DeleteSubjectRelationships(ctx context.Context, orgID, subjectType, subjectID string) (string, error) {
	if subjectType != "folder" && subjectType != "team" {
		return "", fmt.Errorf("%w: subject type", ErrInvalidRelation)
	}
	if err := validateOrgID(orgID); err != nil {
		return "", err
	}
	if err := validateID(subjectID); err != nil {
		return "", err
	}
	response, err := s.client.DeleteRelationships(ctx, &v1.DeleteRelationshipsRequest{
		RelationshipFilter: &v1.RelationshipFilter{
			OptionalSubjectFilter: &v1.SubjectFilter{
				SubjectType:       subjectType,
				OptionalSubjectId: scopedID(orgID, subjectID),
			},
		},
	})
	if err != nil {
		return "", fmt.Errorf("delete subject relationships: %w", err)
	}
	if response.DeletedAt == nil {
		return "", nil
	}
	return response.DeletedAt.Token, nil
}

func (s *SpiceDB) WriteSchema(ctx context.Context, schema string) error {
	_, err := s.client.WriteSchema(ctx, &v1.WriteSchemaRequest{Schema: schema})
	if err != nil {
		return fmt.Errorf("write SpiceDB schema: %w", err)
	}
	return nil
}

func (s *SpiceDB) Close() error {
	return s.client.Close()
}

func validateChange(change RelationshipChange) (string, string, string, string, error) {
	if err := validateOrgID(change.OrgID); err != nil {
		return "", "", "", "", err
	}
	if err := validateID(change.ResourceID); err != nil {
		return "", "", "", "", err
	}
	if err := validateID(change.SubjectID); err != nil {
		return "", "", "", "", err
	}
	if change.SubjectType != "user" && change.SubjectType != "team" {
		return "", "", "", "", fmt.Errorf("%w: subject type", ErrInvalidRelation)
	}

	switch change.ResourceType {
	case "folder":
		if change.Relation != "editor" && change.Relation != "viewer" {
			return "", "", "", "", fmt.Errorf("%w: folder relation", ErrInvalidRelation)
		}
	case "asset":
		if change.Relation != "downloader" && change.Relation != "viewer" {
			return "", "", "", "", fmt.Errorf("%w: asset relation", ErrInvalidRelation)
		}
	case "team":
		if change.Relation != "member" && change.Relation != "admin" {
			return "", "", "", "", fmt.Errorf("%w: team relation", ErrInvalidRelation)
		}
		if change.SubjectType != "user" {
			return "", "", "", "", fmt.Errorf("%w: team subjects must be users", ErrInvalidRelation)
		}
	default:
		return "", "", "", "", fmt.Errorf("%w: resource type", ErrInvalidRelation)
	}

	subjectRelation := ""
	if change.SubjectType == "team" {
		subjectRelation = "member"
	}
	return scopedID(change.OrgID, change.ResourceID), change.SubjectType, scopedID(change.OrgID, change.SubjectID), subjectRelation, nil
}

func validateOrgID(orgID string) error {
	if !safeID.MatchString(orgID) {
		return fmt.Errorf("%w: invalid organization id %q", ErrInvalidID, orgID)
	}
	return nil
}

func validateID(id string) error {
	if !safeID.MatchString(id) {
		return fmt.Errorf("%w: invalid SpiceDB object id %q", ErrInvalidID, id)
	}
	return nil
}

func scopedID(orgID, id string) string {
	return orgID + "/" + id
}

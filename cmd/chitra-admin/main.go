package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"time"

	"github.com/oklog/ulid/v2"

	"github.com/SoftwareOnService/Chitra/internal/authz"
	"github.com/SoftwareOnService/Chitra/internal/config"
	"github.com/SoftwareOnService/Chitra/internal/domain"
	"github.com/SoftwareOnService/Chitra/internal/platform/awsclient"
	"github.com/SoftwareOnService/Chitra/internal/repository"
)

const defaultRootFolderID = "01ARZ3NDEKTSV4RRFFQ69G5FAV"

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	if len(os.Args) < 2 {
		usage()
		os.Exit(2)
	}

	cfg, err := config.Load()
	if err != nil {
		logger.Error("load config", "error", err)
		os.Exit(1)
	}
	ctx := context.Background()

	switch os.Args[1] {
	case "write-schema":
		flags := flag.NewFlagSet("write-schema", flag.ExitOnError)
		schemaPath := flags.String("schema", "authz/schema.zed", "path to schema.zed")
		_ = flags.Parse(os.Args[2:])
		if err := writeSchema(ctx, cfg, *schemaPath); err != nil {
			logger.Error("write schema", "error", err)
			os.Exit(1)
		}
		fmt.Println("schema written")
	case "bootstrap-local":
		flags := flag.NewFlagSet("bootstrap-local", flag.ExitOnError)
		orgID := flags.String("org", "local-org", "organization id")
		userID := flags.String("user", "local-user", "user id")
		folderID := flags.String("folder-id", defaultRootFolderID, "root folder ULID")
		relation := flags.String("relation", "editor", "root folder relation (editor or viewer)")
		schemaPath := flags.String("schema", "authz/schema.zed", "path to schema.zed")
		_ = flags.Parse(os.Args[2:])
		if err := bootstrap(ctx, cfg, *schemaPath, *orgID, *userID, *folderID, *relation); err != nil {
			logger.Error("bootstrap local", "error", err)
			os.Exit(1)
		}
	default:
		usage()
		os.Exit(2)
	}
}

func usage() {
	fmt.Fprintln(os.Stderr, "usage: chitra-admin <write-schema|bootstrap-local> [flags]")
}

func writeSchema(ctx context.Context, cfg config.Config, schemaPath string) error {
	schema, err := os.ReadFile(schemaPath)
	if err != nil {
		return err
	}
	authorizer, err := authz.NewSpiceDB(cfg.SpiceDBEndpoint, cfg.SpiceDBPresharedKey, cfg.SpiceDBPlaintext)
	if err != nil {
		return err
	}
	defer authorizer.Close()
	return authorizer.WriteSchema(ctx, string(schema))
}

func bootstrap(ctx context.Context, cfg config.Config, schemaPath, orgID, userID, folderID, relation string) error {
	if _, err := ulid.Parse(folderID); err != nil {
		return fmt.Errorf("invalid folder id: %w", err)
	}
	if relation != "editor" && relation != "viewer" {
		return fmt.Errorf("invalid relation %q: must be editor or viewer", relation)
	}
	if err := writeSchema(ctx, cfg, schemaPath); err != nil {
		return err
	}

	clients, err := awsclient.New(ctx, cfg)
	if err != nil {
		return err
	}
	store := repository.NewDynamoStore(clients.DynamoDB, cfg.MetadataTable)
	authorizer, err := authz.NewSpiceDB(cfg.SpiceDBEndpoint, cfg.SpiceDBPresharedKey, cfg.SpiceDBPlaintext)
	if err != nil {
		return err
	}
	defer authorizer.Close()

	now := time.Now().UTC()
	folder := domain.NewFolder(orgID, folderID, "", "Root", now)
	if err := store.CreateFolder(ctx, folder); err != nil && !errors.Is(err, repository.ErrConflict) && !errors.Is(err, repository.ErrAlreadyExists) {
		return err
	}
	current, err := store.GetFolder(ctx, orgID, folderID)
	if err != nil {
		return err
	}
	token, err := authorizer.WriteRelationship(ctx, authz.RelationshipChange{
		OrgID:        orgID,
		ResourceType: "folder",
		ResourceID:   folderID,
		Relation:     relation,
		SubjectType:  "user",
		SubjectID:    userID,
		Grant:        true,
	})
	if err != nil {
		return err
	}
	if err := store.CompleteAuthorizationSync(ctx, orgID, "folder", folderID, current.AuthzVersion, token); err != nil {
		return err
	}

	return json.NewEncoder(os.Stdout).Encode(map[string]string{
		"org_id":         orgID,
		"user_id":        userID,
		"root_folder_id": folderID,
		"header_org":     "X-Chitra-Org-ID: " + orgID,
		"header_user":    "X-Chitra-User-ID: " + userID,
	})
}

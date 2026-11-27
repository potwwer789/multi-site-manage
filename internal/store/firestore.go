package store

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"cloud.google.com/go/firestore"
	"google.golang.org/api/iterator"
	"google.golang.org/api/option"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"multi-site-manager/internal/model"
)

const (
	sitesCollection    = "sites"
	commandsSubcol     = "commands"
)

// FirestoreStore persists sites and command logs in Google Cloud Firestore.
type FirestoreStore struct {
	client *firestore.Client
}

// NewFirestoreStore creates a Cloud Firestore client using explicit credentials or ADC.
func NewFirestoreStore(ctx context.Context, projectID, databaseID, credentialsFile string) (*FirestoreStore, error) {
	if strings.TrimSpace(projectID) == "" {
		projectID = firestore.DetectProjectID
	}

	var opts []option.ClientOption
	if strings.TrimSpace(credentialsFile) != "" {
		opts = append(opts, option.WithCredentialsFile(credentialsFile))
	}

	var (
		client *firestore.Client
		err    error
	)
	if strings.TrimSpace(databaseID) != "" {
		client, err = firestore.NewClientWithDatabase(ctx, projectID, databaseID, opts...)
	} else {
		client, err = firestore.NewClient(ctx, projectID, opts...)
	}
	if err != nil {
		return nil, fmt.Errorf("create firestore client: %w", err)
	}

	return &FirestoreStore{client: client}, nil
}

func (f *FirestoreStore) CreateSite(ctx context.Context, site *model.Site) error {
	return f.client.RunTransaction(ctx, func(ctx context.Context, tx *firestore.Transaction) error {
		iter := tx.Documents(
			f.client.Collection(sitesCollection).Where("domain", "==", site.Domain).Limit(1),
		)
		defer iter.Stop()
		if _, err := iter.Next(); err == nil {
			return ErrConflict
		} else if !errors.Is(err, iterator.Done) {
			return err
		}

		docRef := f.client.Collection(sitesCollection).Doc(site.ID)
		if _, err := tx.Get(docRef); err == nil {
			return ErrConflict
		} else if status.Code(err) != codes.NotFound {
			return err
		}

		return tx.Set(docRef, site)
	})
}

func (f *FirestoreStore) GetSite(ctx context.Context, id string) (*model.Site, error) {
	snap, err := f.client.Collection(sitesCollection).Doc(id).Get(ctx)
	if err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, ErrNotFound
		}
		return nil, err
	}
	var site model.Site
	if err := snap.DataTo(&site); err != nil {
		return nil, err
	}
	return &site, nil
}

func (f *FirestoreStore) GetSiteByAPIKey(ctx context.Context, apiKey string) (*model.Site, error) {
	iter := f.client.Collection(sitesCollection).Where("api_key", "==", apiKey).Limit(1).Documents(ctx)
	defer iter.Stop()

	snap, err := iter.Next()
	if errors.Is(err, iterator.Done) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}

	var site model.Site
	if err := snap.DataTo(&site); err != nil {
		return nil, err
	}
	return &site, nil
}

func (f *FirestoreStore) ListSites(ctx context.Context) ([]model.Site, error) {
	iter := f.client.Collection(sitesCollection).OrderBy("created_at", firestore.Desc).Documents(ctx)
	defer iter.Stop()

	var sites []model.Site
	for {
		snap, err := iter.Next()
		if errors.Is(err, iterator.Done) {
			break
		}
		if err != nil {
			return nil, err
		}
		var site model.Site
		if err := snap.DataTo(&site); err != nil {
			return nil, err
		}
		sites = append(sites, site)
	}
	return sites, nil
}

func (f *FirestoreStore) UpdateSite(ctx context.Context, id string, mutate func(*model.Site) error) (*model.Site, error) {
	docRef := f.client.Collection(sitesCollection).Doc(id)
	var updated model.Site

	err := f.client.RunTransaction(ctx, func(ctx context.Context, tx *firestore.Transaction) error {
		snap, err := tx.Get(docRef)
		if err != nil {
			if status.Code(err) == codes.NotFound {
				return ErrNotFound
			}
			return err
		}
		if err := snap.DataTo(&updated); err != nil {
			return err
		}
		oldDomain := updated.Domain
		if err := mutate(&updated); err != nil {
			return err
		}
		if !strings.EqualFold(oldDomain, updated.Domain) {
			iter := tx.Documents(
				f.client.Collection(sitesCollection).Where("domain", "==", updated.Domain).Limit(1),
			)
			defer iter.Stop()
			if dup, err := iter.Next(); err == nil && dup.Ref.ID != id {
				return ErrConflict
			} else if err != nil && !errors.Is(err, iterator.Done) {
				return err
			}
		}
		return tx.Set(docRef, updated)
	})
	if err != nil {
		return nil, err
	}
	return &updated, nil
}

func (f *FirestoreStore) DeleteSite(ctx context.Context, id string) error {
	docRef := f.client.Collection(sitesCollection).Doc(id)
	if _, err := docRef.Get(ctx); err != nil {
		if status.Code(err) == codes.NotFound {
			return ErrNotFound
		}
		return err
	}
	_, err := docRef.Delete(ctx)
	return err
}

func (f *FirestoreStore) RecordCommand(ctx context.Context, cmd *model.CommandRecord) error {
	docRef := f.client.Collection(sitesCollection).Doc(cmd.SiteID)
	if _, err := docRef.Get(ctx); err != nil {
		if status.Code(err) == codes.NotFound {
			return ErrNotFound
		}
		return err
	}
	_, err := docRef.Collection(commandsSubcol).Doc(cmd.ID).Set(ctx, cmd)
	return err
}

func (f *FirestoreStore) ListCommands(ctx context.Context, siteID string, limit int) ([]model.CommandRecord, error) {
	docRef := f.client.Collection(sitesCollection).Doc(siteID)
	if _, err := docRef.Get(ctx); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, ErrNotFound
		}
		return nil, err
	}
	if limit <= 0 {
		limit = 20
	}
	iter := docRef.Collection(commandsSubcol).OrderBy("created_at", firestore.Desc).Limit(limit).Documents(ctx)
	defer iter.Stop()

	var cmds []model.CommandRecord
	for {
		snap, err := iter.Next()
		if errors.Is(err, iterator.Done) {
			break
		}
		if err != nil {
			return nil, err
		}
		var cmd model.CommandRecord
		if err := snap.DataTo(&cmd); err != nil {
			return nil, err
		}
		cmds = append(cmds, cmd)
	}
	return cmds, nil
}

func (f *FirestoreStore) Close() error {
	return f.client.Close()
}

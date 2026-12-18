package actions

import (
	"context"
	"fmt"

	"go.laravel.com/crypt"
	"go.laravel.com/model"

	"github.com/appsyslab/ducklens/duckengine"
	"github.com/appsyslab/ducklens/models"
)

func LoadUserContext(ctx context.Context, userID int64) (duckengine.SessionContext, error) {
	sources, err := model.Query[models.DataSource]().
		Where("user_id", "=", userID).
		OrderBy("name").
		Get(ctx)
	if err != nil {
		return duckengine.SessionContext{}, fmt.Errorf("loading user data sources: %w", err)
	}

	profiles, err := model.Query[models.S3Profile]().
		Where("user_id", "=", userID).
		OrderBy("name").
		Get(ctx)
	if err != nil {
		return duckengine.SessionContext{}, fmt.Errorf("loading user S3 profiles: %w", err)
	}

	ucConns, err := model.Query[models.UCConnection]().
		Where("user_id", "=", userID).
		OrderBy("name").
		Get(ctx)
	if err != nil {
		return duckengine.SessionContext{}, fmt.Errorf("loading user Unity Catalog connections: %w", err)
	}

	sourceSpecs := make([]duckengine.SourceSpec, 0, len(sources))
	for _, s := range sources {
		sourceSpecs = append(sourceSpecs, duckengine.SourceSpec{
			Name:       s.Name,
			Path:       s.Path,
			SourceType: s.SourceType,
			Format:     s.Format,
			Options:    duckengine.ParseOptions(s.OptionsJSON),
		})
	}

	secretSpecs := make([]duckengine.S3SecretSpec, 0, len(profiles))
	for _, p := range profiles {
		secretKey := ""
		if p.SecretAccessKey != "" {
			decrypted, decErr := crypt.DecryptString(ctx, p.SecretAccessKey)
			if decErr != nil {
				return duckengine.SessionContext{}, fmt.Errorf("decrypting S3 secret for %q: %w", p.Name, decErr)
			}
			secretKey = decrypted
		}

		sessionTok := ""
		if p.SessionToken != "" {
			decrypted, decErr := crypt.DecryptString(ctx, p.SessionToken)
			if decErr != nil {
				return duckengine.SessionContext{}, fmt.Errorf("decrypting S3 session token for %q: %w", p.Name, decErr)
			}
			sessionTok = decrypted
		}

		secretSpecs = append(secretSpecs, duckengine.S3SecretSpec{
			Name:            p.Name,
			AuthType:        p.AuthType,
			Region:          p.Region,
			Endpoint:        p.Endpoint,
			URLStyle:        p.URLStyle,
			AWSProfile:      p.AWSProfile,
			AccessKeyID:     p.AccessKeyID,
			SecretAccessKey: secretKey,
			SessionToken:    sessionTok,
		})
	}

	ucSpecs := make([]duckengine.UCSpec, 0, len(ucConns))
	for _, c := range ucConns {
		spec, err := DecryptUCConnection(ctx, c)
		if err != nil {
			return duckengine.SessionContext{}, err
		}
		ucSpecs = append(ucSpecs, spec)
	}

	return duckengine.SessionContext{
		UserID:        userID,
		Sources:       sourceSpecs,
		Secrets:       secretSpecs,
		UCConnections: ucSpecs,
	}, nil
}

func DecryptUCConnection(ctx context.Context, c models.UCConnection) (duckengine.UCSpec, error) {
	tok := ""
	if c.Token != "" {
		decrypted, err := crypt.DecryptString(ctx, c.Token)
		if err != nil {
			return duckengine.UCSpec{}, fmt.Errorf("decrypting UC token for %q: %w", c.Name, err)
		}
		tok = decrypted
	}
	return duckengine.UCSpec{
		Name:          c.Name,
		Endpoint:      c.Endpoint,
		CatalogName:   c.CatalogName,
		DefaultSchema: c.DefaultSchema,
		AWSRegion:     c.AWSRegion,
		Token:         tok,
	}, nil
}

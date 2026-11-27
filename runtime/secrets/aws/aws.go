// Package aws reads secrets from SSM Parameter Store and Secrets Manager for package secrets.
package aws

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"sync"

	awssdk "github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/secretsmanager"
	smtypes "github.com/aws/aws-sdk-go-v2/service/secretsmanager/types"
	"github.com/aws/aws-sdk-go-v2/service/ssm"
	ssmtypes "github.com/aws/aws-sdk-go-v2/service/ssm/types"
	"github.com/elaous/polymorph/runtime/secrets"
)

// Opener opens SSM and Secrets Manager stores with the given configuration.
type Opener struct{ cfg awssdk.Config }

// New returns an opener; a store's own region replaces the configuration's.
func New(cfg awssdk.Config) *Opener { return &Opener{cfg: cfg} }

// Provider is "aws".
func (*Opener) Provider() string { return "aws" }

// OpenStore returns the driver for "ssm" or "secretsmanager".
func (o *Opener) OpenStore(_ context.Context, service, region, kmsKey string) (secrets.Driver, error) {
	cfg := o.cfg.Copy()
	if region != "" {
		cfg.Region = region
	}
	switch service {
	case "ssm":
		return NewSSM(ssm.NewFromConfig(cfg), kmsKey), nil
	case "secretsmanager":
		return NewSecretsManager(secretsmanager.NewFromConfig(cfg), kmsKey), nil
	}
	return nil, fmt.Errorf("secrets: aws has no service %q (use ssm or secretsmanager)", service)
}

// SSMAPI is the part of the SSM client the driver uses.
type SSMAPI interface {
	GetParameter(ctx context.Context, in *ssm.GetParameterInput, opts ...func(*ssm.Options)) (*ssm.GetParameterOutput, error)
	GetParameters(ctx context.Context, in *ssm.GetParametersInput, opts ...func(*ssm.Options)) (*ssm.GetParametersOutput, error)
	GetParametersByPath(ctx context.Context, in *ssm.GetParametersByPathInput, opts ...func(*ssm.Options)) (*ssm.GetParametersByPathOutput, error)
	PutParameter(ctx context.Context, in *ssm.PutParameterInput, opts ...func(*ssm.Options)) (*ssm.PutParameterOutput, error)
}

// getParametersBatch is the most names GetParameters takes.
const getParametersBatch = 10

type ssmDriver struct {
	api    SSMAPI
	kmsKey string
}

// NewSSM wraps an SSM client; kmsKey encrypts what Put writes (empty: the account's default key).
func NewSSM(api SSMAPI, kmsKey string) secrets.Driver { return &ssmDriver{api: api, kmsKey: kmsKey} }

func (d *ssmDriver) Get(ctx context.Context, name string) (string, error) {
	out, err := d.api.GetParameter(ctx, &ssm.GetParameterInput{Name: &name, WithDecryption: awssdk.Bool(true)})
	if err != nil {
		var missing *ssmtypes.ParameterNotFound
		if errors.As(err, &missing) {
			return "", secrets.ErrNotFound
		}
		return "", err
	}
	if out.Parameter == nil || out.Parameter.Value == nil {
		return "", secrets.ErrNotFound
	}
	return *out.Parameter.Value, nil
}

func (d *ssmDriver) GetMany(ctx context.Context, names []string) (map[string]string, error) {
	found := map[string]string{}
	for i := 0; i < len(names); i += getParametersBatch {
		end := min(i+getParametersBatch, len(names))
		out, err := d.api.GetParameters(ctx, &ssm.GetParametersInput{Names: names[i:end], WithDecryption: awssdk.Bool(true)})
		if err != nil {
			return nil, err
		}
		for _, p := range out.Parameters {
			if p.Name != nil && p.Value != nil {
				found[*p.Name] = *p.Value
			}
		}
	}
	return found, nil
}

func (d *ssmDriver) byPath(ctx context.Context, prefix string, decrypt bool) (map[string]string, error) {
	found := map[string]string{}
	var token *string
	for {
		out, err := d.api.GetParametersByPath(ctx, &ssm.GetParametersByPathInput{Path: &prefix, WithDecryption: awssdk.Bool(decrypt), NextToken: token})
		if err != nil {
			return nil, err
		}
		for _, p := range out.Parameters {
			if p.Name != nil {
				found[*p.Name] = awssdk.ToString(p.Value)
			}
		}
		if out.NextToken == nil {
			return found, nil
		}
		token = out.NextToken
	}
}

func (d *ssmDriver) List(ctx context.Context, prefix string) (map[string]string, error) {
	return d.byPath(ctx, prefix, true)
}

func (d *ssmDriver) Names(ctx context.Context, prefix string) ([]string, error) {
	found, err := d.byPath(ctx, prefix, false)
	if err != nil {
		return nil, err
	}
	names := make([]string, 0, len(found))
	for name := range found {
		names = append(names, name)
	}
	sort.Strings(names)
	return names, nil
}

func (d *ssmDriver) Put(ctx context.Context, name, value string) error {
	in := &ssm.PutParameterInput{Name: &name, Value: &value, Type: ssmtypes.ParameterTypeSecureString, Overwrite: awssdk.Bool(true)}
	if d.kmsKey != "" {
		in.KeyId = &d.kmsKey
	}
	_, err := d.api.PutParameter(ctx, in)
	return err
}

// SecretsManagerAPI is the part of the Secrets Manager client the driver uses.
type SecretsManagerAPI interface {
	GetSecretValue(ctx context.Context, in *secretsmanager.GetSecretValueInput, opts ...func(*secretsmanager.Options)) (*secretsmanager.GetSecretValueOutput, error)
	ListSecrets(ctx context.Context, in *secretsmanager.ListSecretsInput, opts ...func(*secretsmanager.Options)) (*secretsmanager.ListSecretsOutput, error)
	PutSecretValue(ctx context.Context, in *secretsmanager.PutSecretValueInput, opts ...func(*secretsmanager.Options)) (*secretsmanager.PutSecretValueOutput, error)
	CreateSecret(ctx context.Context, in *secretsmanager.CreateSecretInput, opts ...func(*secretsmanager.Options)) (*secretsmanager.CreateSecretOutput, error)
}

type smDriver struct {
	api    SecretsManagerAPI
	kmsKey string
}

// NewSecretsManager wraps a Secrets Manager client; kmsKey encrypts secrets Put creates.
func NewSecretsManager(api SecretsManagerAPI, kmsKey string) secrets.Driver {
	return &smDriver{api: api, kmsKey: kmsKey}
}

func (d *smDriver) Get(ctx context.Context, name string) (string, error) {
	out, err := d.api.GetSecretValue(ctx, &secretsmanager.GetSecretValueInput{SecretId: &name})
	if err != nil {
		var missing *smtypes.ResourceNotFoundException
		if errors.As(err, &missing) {
			return "", secrets.ErrNotFound
		}
		return "", err
	}
	if out.SecretString == nil {
		return "", secrets.ErrNotFound
	}
	return *out.SecretString, nil
}

// readers is how many secrets GetMany reads at once.
const readers = 8

func (d *smDriver) GetMany(ctx context.Context, names []string) (map[string]string, error) {
	var (
		mu    sync.Mutex
		wg    sync.WaitGroup
		first error
		found = map[string]string{}
		slots = make(chan struct{}, readers)
	)
	for _, name := range names {
		wg.Add(1)
		slots <- struct{}{}
		go func() {
			defer func() { <-slots; wg.Done() }()
			value, err := d.Get(ctx, name)
			mu.Lock()
			defer mu.Unlock()
			switch {
			case errors.Is(err, secrets.ErrNotFound):
			case err != nil:
				if first == nil {
					first = err
				}
			default:
				found[name] = value
			}
		}()
	}
	wg.Wait()
	if first != nil {
		return nil, first
	}
	return found, nil
}

func (d *smDriver) Names(ctx context.Context, prefix string) ([]string, error) {
	names := []string{}
	var token *string
	for {
		out, err := d.api.ListSecrets(ctx, &secretsmanager.ListSecretsInput{
			Filters:   []smtypes.Filter{{Key: smtypes.FilterNameStringTypeName, Values: []string{prefix + "/"}}},
			NextToken: token,
		})
		if err != nil {
			return nil, err
		}
		for _, secret := range out.SecretList {
			name := awssdk.ToString(secret.Name)
			if strings.HasPrefix(name, prefix+"/") && !strings.Contains(name[len(prefix)+1:], "/") {
				names = append(names, name)
			}
		}
		if out.NextToken == nil {
			break
		}
		token = out.NextToken
	}
	sort.Strings(names)
	return names, nil
}

func (d *smDriver) List(ctx context.Context, prefix string) (map[string]string, error) {
	names, err := d.Names(ctx, prefix)
	if err != nil {
		return nil, err
	}
	return d.GetMany(ctx, names)
}

func (d *smDriver) Put(ctx context.Context, name, value string) error {
	_, err := d.api.PutSecretValue(ctx, &secretsmanager.PutSecretValueInput{SecretId: &name, SecretString: &value})
	var missing *smtypes.ResourceNotFoundException
	if !errors.As(err, &missing) {
		return err
	}
	in := &secretsmanager.CreateSecretInput{Name: &name, SecretString: &value}
	if d.kmsKey != "" {
		in.KmsKeyId = &d.kmsKey
	}
	_, err = d.api.CreateSecret(ctx, in)
	return err
}

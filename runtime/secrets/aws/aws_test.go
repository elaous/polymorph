package aws_test

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"testing"

	awssdk "github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/secretsmanager"
	smtypes "github.com/aws/aws-sdk-go-v2/service/secretsmanager/types"
	"github.com/aws/aws-sdk-go-v2/service/ssm"
	ssmtypes "github.com/aws/aws-sdk-go-v2/service/ssm/types"
	"github.com/elaous/polymorph/runtime/secrets"
	secretsaws "github.com/elaous/polymorph/runtime/secrets/aws"
)

type fakeSSM struct {
	values     map[string]string
	batches    []int
	decrypted  []bool
	pageSize   int
	lastPut    *ssm.PutParameterInput
	failBatch  bool
	pathsAsked []string
}

func (f *fakeSSM) GetParameter(_ context.Context, in *ssm.GetParameterInput, _ ...func(*ssm.Options)) (*ssm.GetParameterOutput, error) {
	if !awssdk.ToBool(in.WithDecryption) {
		return nil, errors.New("GetParameter must decrypt")
	}
	value, ok := f.values[*in.Name]
	if !ok {
		return nil, &ssmtypes.ParameterNotFound{}
	}
	return &ssm.GetParameterOutput{Parameter: &ssmtypes.Parameter{Name: in.Name, Value: &value}}, nil
}

func (f *fakeSSM) GetParameters(_ context.Context, in *ssm.GetParametersInput, _ ...func(*ssm.Options)) (*ssm.GetParametersOutput, error) {
	f.batches = append(f.batches, len(in.Names))
	if len(in.Names) > 10 {
		return nil, errors.New("too many names")
	}
	out := &ssm.GetParametersOutput{}
	for _, name := range in.Names {
		if value, ok := f.values[name]; ok {
			out.Parameters = append(out.Parameters, ssmtypes.Parameter{Name: awssdk.String(name), Value: awssdk.String(value)})
		}
	}
	return out, nil
}

func (f *fakeSSM) GetParametersByPath(_ context.Context, in *ssm.GetParametersByPathInput, _ ...func(*ssm.Options)) (*ssm.GetParametersByPathOutput, error) {
	if awssdk.ToBool(in.Recursive) {
		panic("the driver must list direct children only")
	}
	f.decrypted = append(f.decrypted, awssdk.ToBool(in.WithDecryption))
	var names []string
	for name := range f.values {
		rest, ok := strings.CutPrefix(name, *in.Path+"/")
		if ok && !strings.Contains(rest, "/") && name > awssdk.ToString(in.NextToken) {
			names = append(names, name)
		}
	}
	sort.Strings(names)
	out := &ssm.GetParametersByPathOutput{}
	if f.pageSize > 0 && len(names) > f.pageSize {
		names = names[:f.pageSize]
		out.NextToken = awssdk.String(names[len(names)-1])
	}
	for _, name := range names {
		out.Parameters = append(out.Parameters, ssmtypes.Parameter{Name: awssdk.String(name), Value: awssdk.String(f.values[name])})
	}
	return out, nil
}

func (f *fakeSSM) PutParameter(_ context.Context, in *ssm.PutParameterInput, _ ...func(*ssm.Options)) (*ssm.PutParameterOutput, error) {
	f.lastPut = in
	f.values[*in.Name] = *in.Value
	return &ssm.PutParameterOutput{}, nil
}

func TestSSMReadsAndWrites(t *testing.T) {
	ctx := context.Background()
	fake := &fakeSSM{values: map[string]string{"/app/A": "1"}}
	d := secretsaws.NewSSM(fake, "alias/key")
	if value, err := d.Get(ctx, "/app/A"); err != nil || value != "1" {
		t.Fatalf("%q %v", value, err)
	}
	if _, err := d.Get(ctx, "/app/NOPE"); !errors.Is(err, secrets.ErrNotFound) {
		t.Fatalf("got %v", err)
	}
	if err := d.Put(ctx, "/app/B", "2"); err != nil {
		t.Fatal(err)
	}
	if fake.lastPut.Type != ssmtypes.ParameterTypeSecureString || !awssdk.ToBool(fake.lastPut.Overwrite) || awssdk.ToString(fake.lastPut.KeyId) != "alias/key" {
		t.Fatalf("put: %+v", fake.lastPut)
	}
	if err := secretsaws.NewSSM(fake, "").Put(ctx, "/app/C", "3"); err != nil || fake.lastPut.KeyId != nil {
		t.Fatalf("a put without a key set one: %+v %v", fake.lastPut, err)
	}
}

func TestSSMGetManyBatchesByTenAndSkipsMissing(t *testing.T) {
	fake := &fakeSSM{values: map[string]string{}}
	var names []string
	for i := 0; i < 25; i++ {
		name := fmt.Sprintf("/app/N%02d", i)
		names = append(names, name)
		if i != 7 {
			fake.values[name] = "v"
		}
	}
	found, err := secretsaws.NewSSM(fake, "").GetMany(context.Background(), names)
	if err != nil || len(found) != 24 {
		t.Fatalf("%d %v", len(found), err)
	}
	if fmt.Sprint(fake.batches) != "[10 10 5]" {
		t.Fatalf("batches %v", fake.batches)
	}
}

func TestSSMListPagesAndNamesDoNotDecrypt(t *testing.T) {
	ctx := context.Background()
	fake := &fakeSSM{values: map[string]string{"/app/C": "3", "/app/A": "1", "/app/B": "2", "/app/deep/X": "x"}, pageSize: 2}
	d := secretsaws.NewSSM(fake, "")
	all, err := d.List(ctx, "/app")
	if err != nil || len(all) != 3 || all["/app/B"] != "2" {
		t.Fatalf("%v %v", all, err)
	}
	names, _ := d.Names(ctx, "/app")
	if strings.Join(names, ",") != "/app/A,/app/B,/app/C" {
		t.Fatalf("names %v", names)
	}
	if fmt.Sprint(fake.decrypted) != "[true true false false]" {
		t.Fatalf("decrypt flags %v", fake.decrypted)
	}
}

type fakeSM struct {
	values  map[string]string
	created *secretsmanager.CreateSecretInput
	filters []string
	page    int
}

func (f *fakeSM) GetSecretValue(_ context.Context, in *secretsmanager.GetSecretValueInput, _ ...func(*secretsmanager.Options)) (*secretsmanager.GetSecretValueOutput, error) {
	value, ok := f.values[*in.SecretId]
	if !ok {
		return nil, &smtypes.ResourceNotFoundException{}
	}
	return &secretsmanager.GetSecretValueOutput{SecretString: &value}, nil
}

func (f *fakeSM) ListSecrets(_ context.Context, in *secretsmanager.ListSecretsInput, _ ...func(*secretsmanager.Options)) (*secretsmanager.ListSecretsOutput, error) {
	f.filters = append(f.filters, in.Filters[0].Values[0])
	var names []string
	for name := range f.values {
		if strings.HasPrefix(name, in.Filters[0].Values[0]) && name > awssdk.ToString(in.NextToken) {
			names = append(names, name)
		}
	}
	sort.Strings(names)
	out := &secretsmanager.ListSecretsOutput{}
	if f.page > 0 && len(names) > f.page {
		names = names[:f.page]
		out.NextToken = awssdk.String(names[len(names)-1])
	}
	for _, name := range names {
		out.SecretList = append(out.SecretList, smtypes.SecretListEntry{Name: awssdk.String(name)})
	}
	return out, nil
}

func (f *fakeSM) PutSecretValue(_ context.Context, in *secretsmanager.PutSecretValueInput, _ ...func(*secretsmanager.Options)) (*secretsmanager.PutSecretValueOutput, error) {
	if _, ok := f.values[*in.SecretId]; !ok {
		return nil, &smtypes.ResourceNotFoundException{}
	}
	f.values[*in.SecretId] = *in.SecretString
	return &secretsmanager.PutSecretValueOutput{}, nil
}

func (f *fakeSM) CreateSecret(_ context.Context, in *secretsmanager.CreateSecretInput, _ ...func(*secretsmanager.Options)) (*secretsmanager.CreateSecretOutput, error) {
	f.created = in
	f.values[*in.Name] = *in.SecretString
	return &secretsmanager.CreateSecretOutput{}, nil
}

func TestSecretsManagerReadsListsAndWrites(t *testing.T) {
	ctx := context.Background()
	fake := &fakeSM{values: map[string]string{"/app/B": "2", "/app/A": "1", "/app/deep/X": "x", "/apple/Z": "z"}, page: 1}
	d := secretsaws.NewSecretsManager(fake, "alias/key")
	if _, err := d.Get(ctx, "/app/NOPE"); !errors.Is(err, secrets.ErrNotFound) {
		t.Fatalf("got %v", err)
	}
	names, err := d.Names(ctx, "/app")
	if err != nil || strings.Join(names, ",") != "/app/A,/app/B" {
		t.Fatalf("%v %v", names, err)
	}
	all, _ := d.List(ctx, "/app")
	if len(all) != 2 || all["/app/A"] != "1" {
		t.Fatalf("%v", all)
	}
	if fake.filters[0] != "/app/" {
		t.Fatalf("filters %v", fake.filters)
	}
	found, _ := d.GetMany(ctx, []string{"/app/A", "/app/NOPE"})
	if len(found) != 1 {
		t.Fatalf("%v", found)
	}
	if err := d.Put(ctx, "/app/A", "changed"); err != nil || fake.created != nil {
		t.Fatalf("an existing secret was created again: %v", err)
	}
	if err := d.Put(ctx, "/app/NEW", "n"); err != nil || awssdk.ToString(fake.created.KmsKeyId) != "alias/key" {
		t.Fatalf("%+v %v", fake.created, err)
	}
}

func TestSecretsManagerGetManyReadsEveryNameConcurrently(t *testing.T) {
	fake := &fakeSM{values: map[string]string{}}
	var names []string
	for i := 0; i < 40; i++ {
		name := fmt.Sprintf("/app/N%02d", i)
		names = append(names, name)
		if i%5 != 0 {
			fake.values[name] = name
		}
	}
	found, err := secretsaws.NewSecretsManager(fake, "").GetMany(context.Background(), names)
	if err != nil || len(found) != 32 || found["/app/N01"] != "/app/N01" {
		t.Fatalf("%d %v", len(found), err)
	}
}

func TestTheOpenerNamesItsServices(t *testing.T) {
	o := secretsaws.New(awssdk.Config{Region: "us-east-1"})
	if o.Provider() != "aws" {
		t.Fatal("wrong provider")
	}
	for _, service := range []string{"ssm", "secretsmanager"} {
		if _, err := o.OpenStore(context.Background(), service, "eu-west-1", ""); err != nil {
			t.Errorf("%s: %v", service, err)
		}
	}
	if _, err := o.OpenStore(context.Background(), "kms", "", ""); err == nil || !strings.Contains(err.Error(), `no service "kms"`) {
		t.Errorf("got %v", err)
	}
}

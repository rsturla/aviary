package lambdaconfig

import (
	"context"
	"errors"
	"fmt"
	"os"
	"reflect"
	"strconv"
	"strings"
	"sync"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/ssm"
)

var ssmClient *ssm.Client
var ssmOnce sync.Once

// NewConfig retrieves environment variables or SSM parameters for the given struct type.
// Pass an aws.Config if you need SSM support.
func NewConfig[T any](ctx context.Context, awsCfg *aws.Config) (*T, error) {
	cfg := new(T)
	v := reflect.ValueOf(cfg).Elem()
	t := v.Type()

	// Scan fields for SSM prefix and SSM usage
	var ssmPrefix string
	needsSSM := false
	for i := 0; i < v.NumField(); i++ {
		fieldType := t.Field(i)
		if strings.EqualFold(fieldType.Name, "ConfigSSMPrefix") {
			envVar := fieldType.Tag.Get("env")
			if envVar != "" {
				val, err := getEnvironmentVariable(envVar)
				if err != nil {
					return nil, fmt.Errorf("failed to get SSM prefix environment variable: %w", err)
				}
				ssmPrefix = val
			}
		}
		if fieldType.Tag.Get("ssm") != "" {
			needsSSM = true
		}
	}

	// Initialize SSM client only if needed, using sync.Once for thread safety
	if needsSSM {
		if awsCfg == nil {
			return nil, fmt.Errorf("aws.Config required for SSM fields")
		}
		ssmOnce.Do(func() {
			ssmClient = ssm.NewFromConfig(*awsCfg)
		})
	}

	for i := 0; i < v.NumField(); i++ {
		field := v.Field(i)
		fieldType := t.Field(i)
		envVar := fieldType.Tag.Get("env")
		ssmVar := fieldType.Tag.Get("ssm")

		if envVar == "" && ssmVar == "" {
			return nil, fmt.Errorf("field %q has no env or ssm tag", fieldType.Name)
		}

		var val string
		var err error
		if ssmVar != "" {
			if ssmClient == nil {
				return nil, fmt.Errorf("aws.Config required for SSM field %q", fieldType.Name)
			}
			ssmKey := ssmVar
			if ssmPrefix != "" {
				// Ensure prefix starts with / and ends with /
				if !strings.HasPrefix(ssmPrefix, "/") {
					ssmPrefix = "/" + ssmPrefix
				}
				if !strings.HasSuffix(ssmPrefix, "/") {
					ssmPrefix += "/"
				}
				ssmKey = ssmPrefix + ssmVar
			}
			val, err = getSSMParameter(ctx, ssmClient, ssmKey)
		} else {
			val, err = getEnvironmentVariable(envVar)
		}
		if err != nil {
			return nil, err
		}

		if err := setFieldValue(field, val); err != nil {
			return nil, fmt.Errorf("field %q: %w", fieldType.Name, err)
		}
	}

	return cfg, nil
}

func getEnvironmentVariable(key string) (string, error) {
	val := os.Getenv(key)
	if val == "" {
		return "", fmt.Errorf("missing required environment variable: %s", key)
	}
	return val, nil
}

func getSSMParameter(ctx context.Context, client *ssm.Client, key string) (string, error) {
	param, err := client.GetParameter(ctx, &ssm.GetParameterInput{
		Name:           &key,
		WithDecryption: aws.Bool(true),
	})
	if err != nil {
		return "", fmt.Errorf("failed to get SSM parameter %q: %w", key, err)
	}
	return *param.Parameter.Value, nil
}

func setFieldValue(field reflect.Value, val string) error {
	switch field.Kind() {
	case reflect.String:
		field.SetString(val)
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		num, err := strconv.ParseInt(val, 10, 64)
		if err != nil {
			return fmt.Errorf("invalid integer: %v", err)
		}
		field.SetInt(num)
	case reflect.Bool:
		b, err := strconv.ParseBool(val)
		if err != nil {
			return fmt.Errorf("invalid boolean: %v", err)
		}
		field.SetBool(b)
	default:
		return errors.New("unsupported field type: " + field.Kind().String())
	}
	return nil
}

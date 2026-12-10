package cli

import (
	"fmt"
	"strings"
)

type providerSetupFlagValues struct {
	catalogID       string
	name            string
	model           string
	baseURL         string
	apiKeyEnv       string
	apiKey          string
	apiKeyStdin     bool
	apiKeyFromArgv  bool
	authHeader      string
	authScheme      string
	authHeaderValue string
	customHeaders   map[string]string
	setActive       bool
	json            bool
	verify          bool
}

type providerSetupValueFlagSpec struct {
	name             string
	allowEmptyInline bool
	set              func(*providerSetupFlagValues, string) error
}

type providerSetupBoolFlagSpec struct {
	name string
	set  func(*providerSetupFlagValues)
}

type providerSetupFlagParseOptions struct {
	valueFlags       []providerSetupValueFlagSpec
	boolFlags        []providerSetupBoolFlagSpec
	requireCatalogID bool
	validate         func(*providerSetupFlagValues) error
}

func sharedProviderSetupValueFlagSpecs() []providerSetupValueFlagSpec {
	return []providerSetupValueFlagSpec{
		{
			name: "--name",
			set: func(values *providerSetupFlagValues, value string) error {
				values.name = value
				return nil
			},
		},
		{
			name: "--model",
			set: func(values *providerSetupFlagValues, value string) error {
				values.model = value
				return nil
			},
		},
		{
			name: "--base-url",
			set: func(values *providerSetupFlagValues, value string) error {
				values.baseURL = value
				return nil
			},
		},
		{
			name: "--api-key-env",
			set: func(values *providerSetupFlagValues, value string) error {
				values.apiKeyEnv = value
				return nil
			},
		},
	}
}

func providerSetupValueFlagSpecs(extra ...providerSetupValueFlagSpec) []providerSetupValueFlagSpec {
	return append(sharedProviderSetupValueFlagSpecs(), extra...)
}

func sharedProviderSetupBoolFlagSpecs() []providerSetupBoolFlagSpec {
	return []providerSetupBoolFlagSpec{
		boolProviderSetupFlag("--json", func(values *providerSetupFlagValues) {
			values.json = true
		}),
	}
}

func providerSetupBoolFlagSpecs(extra ...providerSetupBoolFlagSpec) []providerSetupBoolFlagSpec {
	return append(sharedProviderSetupBoolFlagSpecs(), extra...)
}

func setActiveProviderSetupBoolFlagSpec() providerSetupBoolFlagSpec {
	return boolProviderSetupFlag("--set-active", func(values *providerSetupFlagValues) {
		values.setActive = true
	})
}

func parseProviderSetupFlagValues(args []string, parseOptions providerSetupFlagParseOptions) (providerSetupFlagValues, bool, error) {
	values := providerSetupFlagValues{}
	for index := 0; index < len(args); index++ {
		arg := args[index]
		if arg == "-h" || arg == "--help" || arg == "help" {
			return values, true, nil
		}

		matched := false
		for _, flag := range parseOptions.boolFlags {
			if arg != flag.name {
				continue
			}
			flag.set(&values)
			matched = true
			break
		}
		if matched {
			continue
		}

		for _, flag := range parseOptions.valueFlags {
			if arg == flag.name {
				value, next, err := nextFlagValue(args, index, arg)
				if err != nil {
					return values, false, err
				}
				if err := flag.set(&values, value); err != nil {
					return values, false, err
				}
				index = next
				matched = true
				break
			}
			if strings.HasPrefix(arg, flag.name+"=") {
				value, err := inlineProviderSetupFlagValue(arg, flag)
				if err != nil {
					return values, false, err
				}
				if err := flag.set(&values, value); err != nil {
					return values, false, err
				}
				matched = true
				break
			}
		}
		if matched {
			continue
		}

		if strings.HasPrefix(arg, "-") {
			return values, false, execUsageError{fmt.Sprintf("unknown flag %q", arg)}
		}
		if values.catalogID != "" {
			return values, false, execUsageError{fmt.Sprintf("unexpected argument %q", arg)}
		}
		values.catalogID = arg
	}
	if parseOptions.requireCatalogID && strings.TrimSpace(values.catalogID) == "" {
		return values, false, execUsageError{"provider catalog id is required"}
	}
	if parseOptions.validate != nil {
		if err := parseOptions.validate(&values); err != nil {
			return values, false, err
		}
	}
	return values, false, nil
}

func inlineProviderSetupFlagValue(arg string, flag providerSetupValueFlagSpec) (string, error) {
	if flag.allowEmptyInline {
		return strings.TrimSpace(strings.TrimPrefix(arg, flag.name+"=")), nil
	}
	return requiredInlineFlagValue(arg, flag.name)
}

func boolProviderSetupFlag(name string, set func(*providerSetupFlagValues)) providerSetupBoolFlagSpec {
	return providerSetupBoolFlagSpec{name: name, set: set}
}

func valueProviderSetupFlag(name string, set func(*providerSetupFlagValues, string) error) providerSetupValueFlagSpec {
	return providerSetupValueFlagSpec{name: name, set: set}
}

func setProviderSetupCustomHeader(values *providerSetupFlagValues, value string) error {
	key, headerValue, ok := strings.Cut(value, "=")
	key = strings.TrimSpace(key)
	if !ok || key == "" {
		return execUsageError{fmt.Sprintf("invalid header %q; want key=value", value)}
	}
	if values.customHeaders == nil {
		values.customHeaders = map[string]string{}
	}
	values.customHeaders[key] = strings.TrimSpace(headerValue)
	return nil
}

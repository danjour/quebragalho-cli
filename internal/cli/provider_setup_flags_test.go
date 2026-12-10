package cli

import (
	"strings"
	"testing"

	"github.com/quebragalho-dev/quebragalho-cli/internal/config"
	"github.com/quebragalho-dev/quebragalho-cli/internal/providercatalog"
	"github.com/quebragalho-dev/quebragalho-cli/internal/provideronboarding"
	"mvdan.cc/sh/v3/syntax"
)

type commonProviderSetupFlags struct {
	catalogID string
	name      string
	model     string
	baseURL   string
	apiKeyEnv string
}

func commonSetupParse(options setupOptions) commonProviderSetupFlags {
	return commonProviderSetupFlags{
		catalogID: options.catalogID,
		name:      options.name,
		model:     options.model,
		baseURL:   options.baseURL,
		apiKeyEnv: options.apiKeyEnv,
	}
}

func commonProviderSetupParse(options providerSetupOptions) commonProviderSetupFlags {
	return commonProviderSetupFlags{
		catalogID: options.catalogID,
		name:      options.name,
		model:     options.model,
		baseURL:   options.baseURL,
		apiKeyEnv: options.apiKeyEnv,
	}
}

func commonProviderAddParse(options providerAddOptions) commonProviderSetupFlags {
	return commonProviderSetupFlags{
		catalogID: options.catalogID,
		name:      options.name,
		model:     options.model,
		baseURL:   options.baseURL,
		apiKeyEnv: options.apiKeyEnv,
	}
}

func TestProviderSetupParsersCommonFlagsCharacterization(t *testing.T) {
	parsers := map[string]func([]string) (commonProviderSetupFlags, bool, error){
		"setup": func(args []string) (commonProviderSetupFlags, bool, error) {
			options, help, err := parseSetupArgs(args)
			return commonSetupParse(options), help, err
		},
		"providers setup": func(args []string) (commonProviderSetupFlags, bool, error) {
			options, help, err := parseProviderSetupArgs(args)
			return commonProviderSetupParse(options), help, err
		},
		"providers add": func(args []string) (commonProviderSetupFlags, bool, error) {
			options, help, err := parseProviderAddArgs(args)
			return commonProviderAddParse(options), help, err
		},
	}
	commonValues := commonProviderSetupFlags{
		catalogID: "qg",
		name:      "fast provider",
		model:     "modelo çamlı",
		baseURL:   "https://gateway.example/v1",
		apiKeyEnv: "FAST_API_KEY",
	}
	cases := []struct {
		name string
		args []string
		want commonProviderSetupFlags
	}{
		{
			name: "separate values",
			args: []string{
				"qg",
				"--name", "fast provider",
				"--model", "modelo çamlı",
				"--base-url", "https://gateway.example/v1",
				"--api-key-env", "FAST_API_KEY",
			},
			want: commonValues,
		},
		{
			name: "inline values",
			args: []string{
				"qg",
				"--name=fast provider",
				"--model=modelo çamlı",
				"--base-url=https://gateway.example/v1",
				"--api-key-env=FAST_API_KEY",
			},
			want: commonValues,
		},
		{
			name: "inline leading dash model",
			args: []string{"qg", "--model=-fast"},
			want: commonProviderSetupFlags{catalogID: "qg", model: "-fast"},
		},
	}

	for parserName, parse := range parsers {
		for _, tt := range cases {
			t.Run(parserName+"/"+tt.name, func(t *testing.T) {
				got, help, err := parse(tt.args)
				if err != nil {
					t.Fatalf("parse error = %v", err)
				}
				if help {
					t.Fatal("help = true, want false")
				}
				if got != tt.want {
					t.Fatalf("parsed common flags = %#v, want %#v", got, tt.want)
				}
			})
		}
	}
}

func TestProviderSetupParsersErrorCharacterization(t *testing.T) {
	parsers := map[string]func([]string) error{
		"setup": func(args []string) error {
			_, _, err := parseSetupArgs(args)
			return err
		},
		"providers setup": func(args []string) error {
			_, _, err := parseProviderSetupArgs(args)
			return err
		},
		"providers add": func(args []string) error {
			_, _, err := parseProviderAddArgs(args)
			return err
		},
	}
	cases := []struct {
		name         string
		args         []string
		want         string
		wantByParser map[string]string
	}{
		{name: "missing separate value", args: []string{"qg", "--model"}, want: "--model requires a value"},
		{name: "separate value looks like flag", args: []string{"qg", "--model", "-fast"}, want: "--model requires a value"},
		{name: "missing inline value", args: []string{"qg", "--model="}, want: "--model requires a value"},
		{name: "unknown flag", args: []string{"qg", "--bogus"}, want: `unknown flag "--bogus"`},
		{name: "extra positional", args: []string{"qg", "extra"}, want: `unexpected argument "extra"`},
		{
			name: "missing catalog id",
			wantByParser: map[string]string{
				"setup":           "",
				"providers setup": "provider catalog id is required",
				"providers add":   "provider catalog id is required",
			},
		},
	}

	for parserName, parse := range parsers {
		for _, tt := range cases {
			t.Run(parserName+"/"+tt.name, func(t *testing.T) {
				want := tt.want
				if tt.wantByParser != nil {
					want = tt.wantByParser[parserName]
				}
				err := parse(tt.args)
				if want == "" {
					if err != nil {
						t.Fatalf("parse error = %v, want nil", err)
					}
					return
				}
				if err == nil || err.Error() != want {
					t.Fatalf("parse error = %v, want %q", err, want)
				}
			})
		}
	}
}

func TestProviderSetupCommandSpecificFlagsCharacterization(t *testing.T) {
	setup, _, err := parseSetupArgs([]string{"qg", "--json", "--verify", "--api-key", "sk-test", "--name", "fast"})
	if err != nil {
		t.Fatalf("parseSetupArgs error = %v", err)
	}
	if !setup.json || !setup.verify || setup.apiKey != "sk-test" || !setup.apiKeyFromArgv || setup.apiKeyStdin {
		t.Fatalf("unexpected setup options: %#v", setup)
	}
	setup, _, err = parseSetupArgs([]string{"qg", "--api-key-stdin"})
	if err != nil {
		t.Fatalf("parseSetupArgs stdin error = %v", err)
	}
	if !setup.apiKeyStdin || setup.apiKeyFromArgv {
		t.Fatalf("unexpected setup stdin options: %#v", setup)
	}
	if _, _, err = parseSetupArgs([]string{"qg", "--api-key", "sk-test", "--api-key-stdin"}); err == nil || err.Error() != "use either --api-key or --api-key-stdin, not both" {
		t.Fatalf("conflicting setup key flags error = %v", err)
	}

	providerSetup, _, err := parseProviderSetupArgs([]string{"qg", "--json", "--set-active"})
	if err != nil {
		t.Fatalf("parseProviderSetupArgs error = %v", err)
	}
	if !providerSetup.json || !providerSetup.setActive {
		t.Fatalf("unexpected providers setup options: %#v", providerSetup)
	}

	providerAdd, _, err := parseProviderAddArgs([]string{
		"qg", "--json", "--set-active",
		"--auth-header", "X-API-Key",
		"--auth-scheme=Token",
		"--auth-header-value", "secret-value",
		"--header", "X-One=one",
		"--header=X-Two=two",
	})
	if err != nil {
		t.Fatalf("parseProviderAddArgs error = %v", err)
	}
	if !providerAdd.json || !providerAdd.setActive || providerAdd.authHeader != "X-API-Key" || providerAdd.authScheme != "Token" || providerAdd.authHeaderValue != "secret-value" {
		t.Fatalf("unexpected providers add options: %#v", providerAdd)
	}
	if providerAdd.customHeaders["X-One"] != "one" || providerAdd.customHeaders["X-Two"] != "two" {
		t.Fatalf("unexpected custom headers: %#v", providerAdd.customHeaders)
	}
	providerAdd, _, err = parseProviderAddArgs([]string{"qg", "--auth-scheme="})
	if err != nil || providerAdd.authScheme != "" {
		t.Fatalf("empty inline auth scheme = %#v, %v", providerAdd, err)
	}
}

func TestProviderCommandQuotingCharacterization(t *testing.T) {
	cases := []struct {
		name  string
		value string
		want  string
	}{
		{name: "plain", value: "plain-model", want: "plain-model"},
		{name: "spaces", value: "my loaded model", want: `"my loaded model"`},
		{name: "quotes are omitted", value: `say "hi"`, want: ""},
		{name: "unicode", value: "modelo-çamlı", want: "modelo-çamlı"},
		{name: "unicode spaces", value: "modelo çamlı", want: `"modelo çamlı"`},
		{name: "at after first character", value: "user/model@revision", want: "user/model@revision"},
		{name: "empty", value: "", want: `""`},
	}

	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			if got := provideronboarding.QuoteCommandArg(tt.value); got != tt.want {
				t.Fatalf("QuoteCommandArg(%q) = %q, want %q", tt.value, got, tt.want)
			}
			if tt.value != "" {
				wantUse := ""
				wantCheck := ""
				if tt.want != "" {
					wantUse = "qg providers use " + tt.want
					wantCheck = "qg providers check " + tt.want + " --connectivity"
				}
				if got := provideronboarding.UseCommand(tt.value); got != wantUse {
					t.Fatalf("UseCommand(%q) = %q, want %q", tt.value, got, wantUse)
				}
				if got := provideronboarding.CheckCommand(tt.value, true); got != wantCheck {
					t.Fatalf("CheckCommand(%q) = %q, want %q", tt.value, got, wantCheck)
				}
			}
		})
	}

	unsafeValues := []string{
		"$(touch pwned)",
		"`touch pwned`",
		`say "hi"`,
		"it's",
		`a\b`,
		"!pwned",
		"%PATH%",
		"a;b",
		"a&b",
		"a|b",
		"a<b",
		"a>b",
		"a(b",
		"a)b",
		"a{b",
		"a}b",
		"a*b",
		"a?b",
		"a[b",
		"a]b",
		"a~b",
		"a#b",
		"a^b",
		"@args",
		"a\nb",
		"a\tb",
		"\x1b[31m",
	}
	for _, value := range unsafeValues {
		if got := provideronboarding.QuoteCommandArg(value); got != "" {
			t.Fatalf("QuoteCommandArg(%q) = %q, want the value to be omitted", value, got)
		}
		if got := provideronboarding.UseCommand(value); got != "" {
			t.Fatalf("UseCommand(%q) = %q, want no suggested command", value, got)
		}
		if got := provideronboarding.CheckCommand(value, true); got != "" {
			t.Fatalf("CheckCommand(%q) = %q, want no suggested command", value, got)
		}
	}
}

func suggestedCommandArgs(t *testing.T, command string) []string {
	t.Helper()
	file, err := syntax.NewParser().Parse(strings.NewReader(command), "")
	if err != nil {
		t.Fatalf("parse suggested command %q: %v", command, err)
	}
	if len(file.Stmts) != 1 {
		t.Fatalf("suggested command %q has %d statements, want 1", command, len(file.Stmts))
	}
	call, ok := file.Stmts[0].Cmd.(*syntax.CallExpr)
	if !ok || len(call.Assigns) != 0 {
		t.Fatalf("suggested command %q is not a simple command", command)
	}
	args := make([]string, 0, len(call.Args))
	for _, word := range call.Args {
		var value strings.Builder
		for _, part := range word.Parts {
			switch part := part.(type) {
			case *syntax.Lit:
				value.WriteString(part.Value)
			case *syntax.DblQuoted:
				for _, quotedPart := range part.Parts {
					literal, ok := quotedPart.(*syntax.Lit)
					if !ok {
						t.Fatalf("suggested command %q contains shell expansion in %#v", command, quotedPart)
					}
					value.WriteString(unquoteSuggestedDoubleQuotedLiteral(t, literal.Value, command))
				}
			default:
				t.Fatalf("suggested command %q contains unsupported word part %#v", command, part)
			}
		}
		args = append(args, value.String())
	}
	return args
}

func unquoteSuggestedDoubleQuotedLiteral(t *testing.T, value string, command string) string {
	t.Helper()
	var decoded strings.Builder
	for index := 0; index < len(value); index++ {
		if value[index] != '\\' {
			decoded.WriteByte(value[index])
			continue
		}
		if index+1 >= len(value) {
			t.Fatalf("suggested command %q ends with a backslash", command)
		}
		index++
		switch value[index] {
		case '\\', '"':
			decoded.WriteByte(value[index])
		default:
			t.Fatalf("suggested command %q uses unsupported escape \\%c", command, value[index])
		}
	}
	return decoded.String()
}

func requireSuggestedCommandPrefix(t *testing.T, command string, prefix ...string) []string {
	t.Helper()
	args := suggestedCommandArgs(t, command)
	if len(args) < len(prefix) {
		t.Fatalf("suggested command %q decoded to %#v, want prefix %#v", command, args, prefix)
	}
	for index, want := range prefix {
		if args[index] != want {
			t.Fatalf("suggested command %q decoded to %#v, want prefix %#v", command, args, prefix)
		}
	}
	return args[len(prefix):]
}

func TestProviderOnboardingSuggestedCommandsRoundTripThroughRealParsers(t *testing.T) {
	descriptor, err := providercatalog.Require("qg")
	if err != nil {
		t.Fatalf("Require(qg): %v", err)
	}
	name := "fast provider"
	model := "-fast model"

	addCommand := provideronboarding.SetupCommandWithModel(descriptor, name, model, true)
	addArgs := requireSuggestedCommandPrefix(t, addCommand, "qg", "providers", "add")
	addOptions, help, err := parseProviderAddArgs(addArgs)
	if err != nil {
		t.Fatalf("suggested add command is rejected by the real parser: %v", err)
	}
	if help || addOptions.catalogID != "qg" || addOptions.name != name || addOptions.model != model || addOptions.apiKeyEnv != "QUEBRAGALHO_API_KEY" || !addOptions.setActive {
		t.Fatalf("suggested add command decoded differently through the real parser: %#v", addOptions)
	}

	useArgs := requireSuggestedCommandPrefix(t, provideronboarding.UseCommand(name), "qg", "providers", "use")
	useOptions, help, err := parseProviderUseArgs(useArgs)
	if err != nil || help || useOptions.name != name {
		t.Fatalf("suggested use command = %#v, help %v, err %v", useOptions, help, err)
	}

	checkArgs := requireSuggestedCommandPrefix(t, provideronboarding.CheckCommand(name, true), "qg", "providers", "check")
	checkOptions, help, err := parseProviderCheckArgs(checkArgs)
	if err != nil || help || checkOptions.name != name || !checkOptions.connectivity {
		t.Fatalf("suggested check command = %#v, help %v, err %v", checkOptions, help, err)
	}
}

func TestProvidersSetupSuggestedAddCommandRoundTripsThroughRealParser(t *testing.T) {
	options := providerSetupOptions{
		catalogID: "qg",
		name:      "fast provider",
		model:     "-modelo çamlı",
		baseURL:   "https://gateway.example/v1",
		apiKeyEnv: "FAST_API_KEY",
		setActive: true,
	}
	profile := config.ProviderProfile{CatalogID: "qg", Name: "fast provider", APIKeyEnv: "FAST_API_KEY"}
	command := providerSetupAddCommand(options, profile)
	args := requireSuggestedCommandPrefix(t, command, "qg", "providers", "add")

	parsed, help, err := parseProviderAddArgs(args)
	if err != nil {
		t.Fatalf("providers setup suggested a command rejected by the real parser: command %q error %v", command, err)
	}
	if help || parsed.catalogID != options.catalogID || parsed.name != options.name || parsed.model != options.model || parsed.baseURL != options.baseURL || parsed.apiKeyEnv != options.apiKeyEnv || !parsed.setActive {
		t.Fatalf("providers setup command decoded differently through the real parser: %#v", parsed)
	}
}

func TestProvidersSetupSuggestedAddCommandOmitsUnsafeValues(t *testing.T) {
	for _, model := range []string{"$(touch pwned)", "`touch pwned`", `model "quoted"`} {
		options := providerSetupOptions{catalogID: "qg", name: "fast provider", model: model, setActive: true}
		profile := config.ProviderProfile{CatalogID: "qg", Name: "fast provider", APIKeyEnv: "FAST_API_KEY"}
		if got := providerSetupAddCommand(options, profile); got != "" {
			t.Fatalf("providerSetupAddCommand with unsafe model %q = %q, want no suggested command", model, got)
		}
	}
}

func TestSetupSuggestedCheckCommandRoundTripsThroughRealParser(t *testing.T) {
	name := "provider çamlı"
	args := requireSuggestedCommandPrefix(t, setupCheckCommand(name), "qg", "providers", "check")

	parsed, help, err := parseProviderCheckArgs(args)
	if err != nil || help || parsed.name != name || !parsed.connectivity {
		t.Fatalf("setup check command = %#v, help %v, err %v", parsed, help, err)
	}
}

func TestSetupSuggestedCheckCommandOmitsUnsafeProviderName(t *testing.T) {
	name := `provider "çamlı"`
	if got, want := setupCheckCommand(name), "qg providers check --connectivity"; got != want {
		t.Fatalf("setupCheckCommand(%q) = %q, want the valueless fallback %q", name, got, want)
	}
}

func TestCatalogSuggestedProvidersSetupCommandsRoundTripThroughRealParser(t *testing.T) {
	output := runProviderCatalogOnboarding(t)
	commands := 0
	for _, line := range strings.Split(output, "\n") {
		line = strings.TrimSpace(line)
		if !strings.HasPrefix(line, "setup: ") {
			continue
		}
		commands++
		command := strings.TrimPrefix(line, "setup: ")
		args := requireSuggestedCommandPrefix(t, command, "qg", "providers", "setup")
		parsed, help, err := parseProviderSetupArgs(args)
		if err != nil || help || strings.TrimSpace(parsed.catalogID) == "" || !parsed.setActive {
			t.Fatalf("catalog setup command %q = %#v, help %v, err %v", command, parsed, help, err)
		}
	}
	if commands == 0 {
		t.Fatal("providers catalog did not emit a setup command")
	}
}

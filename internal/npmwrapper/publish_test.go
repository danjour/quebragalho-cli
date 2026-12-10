package npmwrapper

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"
)

type fakeNpmRegistry struct {
	Versions          []string          `json:"versions"`
	Tags              map[string]string `json:"tags"`
	Tarballs          []string          `json:"tarballs"`
	TarballAfterCalls map[string]int    `json:"tarballAfterCalls"`
	TarballCalls      map[string]int    `json:"tarballCalls"`
	HideVersionField  bool              `json:"hideVersionField"`
	StaleLatest       string            `json:"staleLatest"`
	LagLatestReads    int               `json:"lagLatestReads"`
	AfterWrapper      bool              `json:"afterWrapper"`
}

const fakeRegistryNpmScript = `#!/bin/sh
state=$FAKE_REGISTRY
printf '%s\n' "$*" >> "$FAKE_NPM_LOG"
contains() {
  [ -f "$state/$1" ] || return 1
  while IFS= read -r value; do
    [ "$value" = "$2" ] && return 0
  done < "$state/$1"
  return 1
}
if [ "$1" = view ]; then
  version=${2##*@}
  case "$3" in
  version)
    [ ! -f "$state/hide_version_field" ] && contains versions "$version" || exit 1
    printf '%s\n' "$version"
    exit 0
    ;;
  dist.tarball)
    contains versions "$version" || exit 1
    printf 'https://registry.test/%s.tgz\n' "$version"
    exit 0
    ;;
  dist-tags.latest)
    if [ -f "$state/after_wrapper" ] && [ -f "$state/lag_latest_reads" ]; then
      lag=$(cat "$state/lag_latest_reads")
      if [ "$lag" -gt 0 ]; then
        printf '%s\n' "$((lag - 1))" > "$state/lag_latest_reads"
        if [ -f "$state/stale_latest" ]; then
          cat "$state/stale_latest"
          exit 0
        fi
        exit 1
      fi
    fi
    if [ -f "$state/tag.latest" ]; then
      cat "$state/tag.latest"
      exit 0
    fi
    exit 1
    ;;
  esac
  exit 1
fi
if [ "$1" = publish ]; then
  line=$(cat package.json) || exit 1
  version=$(printf '%s\n' "$line" | sed -n 's/.*"version"[[:space:]]*:[[:space:]]*"\([^"]*\)".*/\1/p')
  [ -n "$version" ] || exit 1
  tag=latest
  while [ "$#" -gt 0 ]; do
    if [ "$1" = --tag ] && [ "$#" -gt 1 ]; then tag=$2; fi
    shift
  done
  if [ "$tag" = latest ]; then touch "$state/after_wrapper"; fi
  printf '%s\n' "$version" >> "$state/versions"
  if [ ! -f "$state/tarball_after_calls.$version" ]; then
    printf '%s\n' "$version" >> "$state/tarballs"
  fi
  printf '%s\n' "$version" > "$state/tag.$tag"
  exit 0
fi
exit 1
`

const fakeRegistryCurlScript = `#!/bin/sh
state=$FAKE_REGISTRY
for url in "$@"; do :; done
printf 'curl GET %s\n' "$url" >> "$FAKE_NPM_LOG"
version=${url##*/}
version=${version%.tgz}
if [ -f "$state/tarballs" ]; then
  while IFS= read -r value; do
    [ "$value" = "$version" ] && exit 0
  done < "$state/tarballs"
fi
calls_file="$state/tarball_calls.$version"
calls=0
[ -f "$calls_file" ] && calls=$(cat "$calls_file")
calls=$((calls + 1))
printf '%s\n' "$calls" > "$calls_file"
needed_file="$state/tarball_after_calls.$version"
if [ -f "$needed_file" ]; then
  needed=$(cat "$needed_file")
  if [ "$calls" -ge "$needed" ]; then
    printf '%s\n' "$version" >> "$state/tarballs"
    exit 0
  fi
fi
exit 1
`

func writeFakeRegistry(t *testing.T, f publishFixture, raw string) {
	t.Helper()
	var registry fakeNpmRegistry
	if err := json.Unmarshal([]byte(raw), &registry); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(f.registry, 0o700); err != nil {
		t.Fatal(err)
	}
	writeStateLines(t, filepath.Join(f.registry, "versions"), registry.Versions)
	writeStateLines(t, filepath.Join(f.registry, "tarballs"), registry.Tarballs)
	for tag, version := range registry.Tags {
		writeFixtureFile(t, filepath.Join(f.registry, "tag."+tag), version+"\n", 0o644)
	}
	for version, calls := range registry.TarballAfterCalls {
		writeFixtureFile(t, filepath.Join(f.registry, "tarball_after_calls."+version), strconv.Itoa(calls)+"\n", 0o644)
	}
	for version, calls := range registry.TarballCalls {
		writeFixtureFile(t, filepath.Join(f.registry, "tarball_calls."+version), strconv.Itoa(calls)+"\n", 0o644)
	}
	if registry.HideVersionField {
		writeFixtureFile(t, filepath.Join(f.registry, "hide_version_field"), "", 0o644)
	}
	if registry.StaleLatest != "" {
		writeFixtureFile(t, filepath.Join(f.registry, "stale_latest"), registry.StaleLatest+"\n", 0o644)
	}
	if registry.LagLatestReads > 0 {
		writeFixtureFile(t, filepath.Join(f.registry, "lag_latest_reads"), strconv.Itoa(registry.LagLatestReads)+"\n", 0o644)
	}
	if registry.AfterWrapper {
		writeFixtureFile(t, filepath.Join(f.registry, "after_wrapper"), "", 0o644)
	}
}

func writeStateLines(t *testing.T, path string, lines []string) {
	t.Helper()
	if len(lines) == 0 {
		return
	}
	writeFixtureFile(t, path, strings.Join(lines, "\n")+"\n", 0o644)
}

func readStateLines(path string) []string {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	var out []string
	for _, line := range strings.Split(strings.TrimSpace(string(data)), "\n") {
		if line != "" {
			out = append(out, line)
		}
	}
	return out
}

func readFakeRegistry(f publishFixture) fakeNpmRegistry {
	registry := fakeNpmRegistry{
		Versions: readStateLines(filepath.Join(f.registry, "versions")),
		Tarballs: readStateLines(filepath.Join(f.registry, "tarballs")),
		Tags:     map[string]string{},
	}
	entries, err := os.ReadDir(f.registry)
	if err != nil {
		return registry
	}
	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), "tag.") {
			data, _ := os.ReadFile(filepath.Join(f.registry, entry.Name()))
			registry.Tags[strings.TrimPrefix(entry.Name(), "tag.")] = strings.TrimSpace(string(data))
		}
	}
	return registry
}

type publishFixture struct {
	npmDir   string
	registry string
	npmLog   string
}

func newPublishFixture(t *testing.T, name string, version string, platforms []string) publishFixture {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("publish-packages.sh is a bash script run on the Linux release runner")
	}
	requireNode(t)
	requireCommand(t, "bash")
	root := t.TempDir()
	f := publishFixture{
		npmDir:   filepath.Join(root, "npm"),
		registry: filepath.Join(root, "registry.json"),
		npmLog:   filepath.Join(root, "npm-calls.log"),
	}
	if err := os.MkdirAll(f.registry, 0o700); err != nil {
		t.Fatal(err)
	}
	aliases := map[string]string{}
	for _, platform := range platforms {
		aliases[name+"-"+platform] = "npm:" + name + "@" + version + "-" + platform
		writeFixtureFile(t, filepath.Join(f.npmDir, "platforms", "qg-"+platform, "package.json"),
			`{"name":"`+name+`","version":"`+version+"-"+platform+`"}`, 0o644)
	}
	wrapper, err := json.Marshal(map[string]any{"name": name, "version": version, "optionalDependencies": aliases})
	if err != nil {
		t.Fatal(err)
	}
	writeFixtureFile(t, filepath.Join(f.npmDir, "wrapper", "package.json"), string(wrapper), 0o644)
	shimDir := filepath.Join(root, "shims")
	writeFixtureFile(t, filepath.Join(shimDir, "npm"), fakeRegistryNpmScript, 0o755)
	writeFixtureFile(t, filepath.Join(shimDir, "curl"), fakeRegistryCurlScript, 0o755)
	t.Setenv("PATH", shimDir+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("FAKE_REGISTRY", f.registry)
	t.Setenv("FAKE_NPM_LOG", f.npmLog)
	t.Setenv("QG_NPM_PUBLISH_RETRY_DELAY", "0")
	return f
}

func (f publishFixture) run(t *testing.T) (string, error) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	script := filepath.Join(repoRoot(t), "scripts", "npm", "publish-packages.sh")
	output, err := exec.CommandContext(ctx, "bash", script, f.npmDir).CombinedOutput()
	return string(output), err
}

func (f publishFixture) publishes(t *testing.T) []string {
	t.Helper()
	var got []string
	for _, line := range readLines(t, f.npmLog) {
		if strings.HasPrefix(line, "publish") {
			got = append(got, line)
		}
	}
	return got
}

func TestPublishPackagesOrderAndTags(t *testing.T) {
	f := newPublishFixture(t, "@quebragalho-dev/cli", "0.0.16", []string{"linux-x64", "darwin-arm64"})
	output, err := f.run(t)
	if err != nil {
		t.Fatalf("publish-packages.sh failed: %v\n%s", err, output)
	}
	assertLines(t, "npm publishes", f.publishes(t), []string{
		"publish --access public --ignore-scripts --tag platform",
		"publish --access public --ignore-scripts --tag platform",
		"publish --access public --ignore-scripts",
	})
	registry := readFakeRegistry(f)
	if registry.Tags["latest"] != "0.0.16" || len(registry.Versions) != 3 {
		t.Fatalf("registry = %+v, want three versions and latest 0.0.16", registry)
	}
	if !strings.Contains(output, "dist-tag latest of @quebragalho-dev/cli is 0.0.16.") {
		t.Fatalf("output = %s, want the latest confirmation for the payloads' own name", output)
	}
}

func TestPublishPackagesRerunSkipsWhatWentOut(t *testing.T) {
	f := newPublishFixture(t, "@quebragalho/cli", "0.0.16", []string{"linux-x64", "darwin-arm64"})
	writeFakeRegistry(t, f, `{"versions":["0.0.16-linux-x64"],"tarballs":["0.0.16-linux-x64"],"tags":{"platform":"0.0.16-linux-x64","latest":"0.0.15"}}`)
	output, err := f.run(t)
	if err != nil {
		t.Fatalf("publish-packages.sh failed: %v\n%s", err, output)
	}
	assertLines(t, "npm publishes", f.publishes(t), []string{
		"publish --access public --ignore-scripts --tag platform",
		"publish --access public --ignore-scripts",
	})
	if !strings.Contains(output, "@quebragalho/cli@0.0.16-linux-x64 is already on the registry") {
		t.Fatalf("output = %s, want the skipped version named", output)
	}
}

func TestPublishPackagesRefusesMismatchedPayloads(t *testing.T) {
	f := newPublishFixture(t, "@quebragalho/cli", "0.0.16", []string{"linux-x64"})
	writeFixtureFile(t, filepath.Join(f.npmDir, "platforms", "qg-linux-x64", "package.json"), `{"name":"@quebragalho-dev/cli","version":"0.0.16-linux-x64"}`, 0o644)
	output, err := f.run(t)
	if err == nil {
		t.Fatalf("publish-packages.sh succeeded with a payload of another name:\n%s", output)
	}
	if !strings.Contains(output, "is @quebragalho-dev/cli, not @quebragalho/cli") {
		t.Fatalf("output = %s, want the mismatch named", output)
	}
	if _, statErr := os.Stat(f.npmLog); statErr == nil && len(f.publishes(t)) != 0 {
		t.Fatalf("published %v before refusing", f.publishes(t))
	}
}

func installSleepRecorder(t *testing.T) string {
	t.Helper()
	shimDir := t.TempDir()
	sleepLog := filepath.Join(shimDir, "sleep.log")
	writeFixtureFile(t, filepath.Join(shimDir, "sleep"),
		"#!/bin/sh\nprintf '%s\\n' \"$1\" >> "+shellQuote(sleepLog)+"\n", 0o755)
	t.Setenv("PATH", shimDir+string(os.PathListSeparator)+os.Getenv("PATH"))
	return sleepLog
}

func TestPublishPackagesWaitsForPlatformTarballsBeforeWrapper(t *testing.T) {
	f := newPublishFixture(t, "@quebragalho/cli", "0.0.24", []string{"linux-x64"})
	writeFakeRegistry(t, f,
		`{"versions":[],"tags":{"latest":"0.0.23"},"tarballAfterCalls":{"0.0.24-linux-x64":2}}`)

	output, err := f.run(t)
	if err != nil {
		t.Fatalf("publish-packages.sh failed while waiting for a platform tarball: %v\n%s", err, output)
	}
	const platformGet = "curl GET https://registry.test/0.0.24-linux-x64.tgz"
	getsBeforeWrapper := 0
	wrapperPublished := false
	for _, line := range readLines(t, f.npmLog) {
		if line == platformGet {
			getsBeforeWrapper++
		}
		if line == "publish --access public --ignore-scripts" {
			wrapperPublished = true
			break
		}
	}
	if !wrapperPublished {
		t.Fatalf("wrapper was not published; log:\n%s", strings.Join(readLines(t, f.npmLog), "\n"))
	}
	if getsBeforeWrapper != 2 {
		t.Fatalf("platform tarball GETs before the wrapper publish = %d, want 2; log:\n%s", getsBeforeWrapper, strings.Join(readLines(t, f.npmLog), "\n"))
	}
	if !strings.Contains(output, "all platform versions are downloadable") {
		t.Fatalf("output = %s, want platform availability confirmation", output)
	}
}

func TestPublishPackagesFailsWhenAPlatformTarballNeverDownloads(t *testing.T) {
	f := newPublishFixture(t, "@quebragalho/cli", "0.0.24", []string{"linux-x64"})
	t.Setenv("QG_NPM_PUBLISH_RETRY_ATTEMPTS", "2")
	writeFakeRegistry(t, f,
		`{"versions":[],"tags":{"latest":"0.0.23"},"tarballAfterCalls":{"0.0.24-linux-x64":99}}`)

	output, err := f.run(t)
	if err == nil {
		t.Fatalf("publish-packages.sh published the wrapper even though the platform tarball never downloaded:\n%s", output)
	}
	if !strings.Contains(output, "platform versions are not downloadable yet") {
		t.Fatalf("output = %s, want a clear platform-download timeout", output)
	}
	for _, line := range f.publishes(t) {
		if line == "publish --access public --ignore-scripts" {
			t.Fatalf("wrapper was published before its platform payload could download; publishes=%v", f.publishes(t))
		}
	}
}

func TestPublishPackagesFailsWhenPublishedVersionMetadataNeverAppears(t *testing.T) {
	f := newPublishFixture(t, "@quebragalho/cli", "0.0.24", []string{"linux-x64"})
	t.Setenv("QG_NPM_PUBLISH_RETRY_ATTEMPTS", "2")
	writeFakeRegistry(t, f,
		`{"versions":[],"tags":{"latest":"0.0.23"},"hideVersionField":true}`)

	output, err := f.run(t)
	if err == nil {
		t.Fatalf("publish-packages.sh succeeded even though npm view never exposed the platform version:\n%s", output)
	}
	if !strings.Contains(output, "platform versions are not downloadable yet") {
		t.Fatalf("output = %s, want a clear availability timeout", output)
	}
}

func TestPublishPackagesWaitsForWrapperTarballBeforeSuccess(t *testing.T) {
	f := newPublishFixture(t, "@quebragalho/cli", "0.0.24", []string{"linux-x64"})
	t.Setenv("QG_NPM_PUBLISH_RETRY_ATTEMPTS", "2")
	writeFakeRegistry(t, f,
		`{"versions":[],"tags":{"latest":"0.0.23"},"tarballAfterCalls":{"0.0.24":99}}`)

	output, err := f.run(t)
	if err == nil {
		t.Fatalf("publish-packages.sh succeeded even though the wrapper tarball never downloaded:\n%s", output)
	}
	if !strings.Contains(output, "wrapper version 0.0.24 is not downloadable yet") {
		t.Fatalf("output = %s, want a clear wrapper-download timeout", output)
	}
}

func TestPublishPackagesWaitsUpToThirtyMinutesForLatestPropagation(t *testing.T) {
	t.Run("succeeds when latest catches up after several minutes", func(t *testing.T) {
		f := newPublishFixture(t, "@quebragalho/cli", "0.0.21", []string{"linux-x64"})
		sleepLog := installSleepRecorder(t)
		t.Setenv("QG_NPM_PUBLISH_RETRY_DELAY", "")
		writeFakeRegistry(t, f,
			`{"versions":[],"tags":{"latest":"0.0.20"},"staleLatest":"0.0.20","lagLatestReads":18}`)

		output, err := f.run(t)
		if err != nil {
			t.Fatalf("publish-packages.sh gave up before latest caught up: %v\n%s", err, output)
		}
		if !strings.Contains(output, "dist-tag latest of @quebragalho/cli is 0.0.21.") {
			t.Fatalf("output = %s, want latest 0.0.21 confirmation", output)
		}
		sleeps := readLines(t, sleepLog)
		if len(sleeps) != 18 {
			t.Fatalf("sleep count = %d (%v), want 18", len(sleeps), sleeps)
		}
		for _, s := range sleeps {
			if s != "20" {
				t.Fatalf("default retry delay = %q, want 20s", s)
			}
		}
	})

	t.Run("fails after exhausting the full 30-minute window", func(t *testing.T) {
		f := newPublishFixture(t, "@quebragalho/cli", "0.0.21", []string{"linux-x64"})
		sleepLog := installSleepRecorder(t)
		t.Setenv("QG_NPM_PUBLISH_RETRY_DELAY", "")
		writeFakeRegistry(t, f,
			`{"versions":[],"tags":{"latest":"0.0.20"},"staleLatest":"0.0.20","lagLatestReads":999}`)

		output, err := f.run(t)
		if err == nil {
			t.Fatalf("publish-packages.sh succeeded even though latest never moved:\n%s", output)
		}
		if !strings.Contains(output, "dist-tag latest of @quebragalho/cli is 0.0.20, expected 0.0.21") {
			t.Fatalf("output = %s, want expected-version failure", output)
		}
		sleeps := readLines(t, sleepLog)
		if len(sleeps) != 90 {
			t.Fatalf("sleep count = %d (%v), want 90 intervals of 20s (1800s total)", len(sleeps), sleeps)
		}
	})
}

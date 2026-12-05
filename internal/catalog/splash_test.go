package catalog_test

import (
	"encoding/json"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/temper-sh/temper/internal/catalog"
	"github.com/temper-sh/temper/internal/manifest"
	"github.com/temper-sh/temper/internal/render"
	"github.com/temper-sh/temper/internal/runtimeconfig"

	"gopkg.in/yaml.v3"
)

const splashLayout = "qwen3.8-27b-q4xl-splash"

func splash17Catalog(t *testing.T) catalog.Document {
	t.Helper()
	doc := splashCatalog(t)
	p := doc.Presets[splashLayout]
	e := doc.Engines[p.Engine]
	e.Adapter = "splash/v2"
	e.Supply.Release.Version = "1.7.0"
	e.Supply.Release.Artifact.Locator = "https://github.com/incoai/splash/releases/download/1.7.0/splash-1.7.0-arm64-macos26.tar.gz"
	e.Supply.Release.Artifact.ArchiveRoot = "splash-1.7.0-arm64-macos26"
	doc.Engines[p.Engine] = e
	for i := range p.Profiles {
		p.Profiles[i].EngineConfig.Kind = "splash/v2"
		p.Profiles[i].EngineConfig.Splash.Kind = "splash/v2"
	}
	doc.Presets[splashLayout] = p
	return doc
}

func TestSplash17ProjectsReleaseAndRendersBothProcessesAtPreparedPath(t *testing.T) {
	doc := splash17Catalog(t)
	locked := compileSplash(t, doc)
	raw, _ := json.Marshal(locked)
	var round catalog.Lock
	if err := json.Unmarshal(raw, &round); err != nil {
		t.Fatal(err)
	}
	projection, err := round.Projections()
	if err != nil {
		t.Fatal(err)
	}
	encoded, _ := yaml.Marshal(projection.Manifest)
	m, err := manifest.Parse(encoded)
	if err != nil || m.Layouts[splashLayout].EngineVersion != "1.7.0" {
		t.Fatal("release lost through lock/manifest projection", err)
	}
	prepared := "/temper path/prepared/splash/selection/models/.resolved/exact"
	inputs := render.Inputs{StartPort: 10001, Manifest: m, Lock: projection.Artifacts, Mode: locked.Preset, Root: "/temper path", SplashModels: map[string]string{splashLayout: prepared}}
	bundle, err := render.Build(inputs)
	if err != nil {
		t.Fatal(err)
	}
	commands, err := render.Commands(inputs)
	if err != nil {
		t.Fatal(err)
	}
	for _, artifact := range bundle.Artifacts {
		if artifact.Path != "runtime/requirements.json" {
			continue
		}
		r, err := runtimeconfig.Parse(artifact.Data)
		if err != nil {
			t.Fatal(err)
		}
		for _, requirement := range r.Requirements {
			if requirement.Role != "engine" && requirement.Role != "frontend" {
				continue
			}
			if !slices.Contains(requirement.Arguments, prepared) || slices.Contains(requirement.Arguments, "--tokenizer") {
				t.Fatal("requirements did not bind prepared directory", requirement)
			}
			if requirement.Role == "frontend" {
				if !slices.Contains(requirement.Arguments, "--chat-template-file") || !slices.Equal(requirement.Arguments, commands[splashLayout].Runtime().Requirement.Arguments) {
					t.Fatal("managed and execution frontend arguments differ", requirement)
				}
			} else if !slices.Equal(requirement.RelaunchArguments, commands[splashLayout].Runtime().AdditionalRequirements[0].RelaunchArguments) || len(requirement.RelaunchArguments) == 0 {
				t.Fatal("render generation lost the exact relaunch identity", requirement)
			}
		}
	}
}

func TestSplashSplitGGUFLocksEachTargetShard(t *testing.T) {
	doc := splash17Catalog(t)
	p := doc.Presets[splashLayout]
	a := doc.Artifacts[p.Artifact]
	a.Files = []catalog.File{
		{Path: "quant/model-00001-of-00002.gguf", Bytes: 7, SHA256: strings.Repeat("a", 64)},
		{Path: "quant/model-00002-of-00002.gguf", Bytes: 5, SHA256: strings.Repeat("b", 64)},
	}
	p.Artifact, p.Template = "split-target", catalog.BuiltinTemplate
	doc.Artifacts[p.Artifact], doc.Presets[splashLayout] = a, p
	original := compileSplash(t, doc)
	raw, err := catalog.MarshalLock(original)
	if err != nil {
		t.Fatal(err)
	}
	locked, err := catalog.ParseLock(raw)
	if err != nil {
		t.Fatal(err)
	}
	pr, err := locked.Projections()
	if err != nil {
		t.Fatal(err)
	}
	layout := pr.Manifest.Layouts[splashLayout]
	entry := pr.Artifacts.Entries[splashLayout]
	if !slices.Equal(layout.Model.Files, a.FilePaths()) || len(entry.Files) != len(a.Files) {
		t.Fatal(layout.Model, entry.Files)
	}
	for i, f := range a.Files {
		if entry.Files[i].Name != f.Path || entry.Files[i].SHA256 != f.SHA256 {
			t.Fatal("shard identity lost", f, entry.Files[i])
		}
	}
	if entry.Draft == nil || entry.Draft.Repo == entry.Repo {
		t.Fatal("draft lost its independent source")
	}
	a.Files[1].SHA256 = strings.Repeat("c", 64)
	if catalog.SameExecution(original, compileSplash(t, doc)) {
		t.Fatal("changed second shard reused execution identity")
	}
	layout.EngineVersion = "1.3.2"
	pr.Manifest.Layouts[splashLayout] = layout
	if err := pr.Manifest.Validate(); err == nil || !strings.Contains(err.Error(), "split GGUF") {
		t.Fatal("legacy preparation accepted a split in a standalone manifest", err)
	}
	a.Files = a.Files[:1]
	doc.Artifacts[p.Artifact] = a
	if _, err := catalog.CompilePreset(doc, splashLayout, 0, 0, doc.Runtime.Router.Target); err == nil || !strings.Contains(err.Error(), "GGUF split") {
		t.Fatal("incomplete artifact accepted", err)
	}
}

func TestSplashSourceAdapterSurvivesLockAndManifestRoundTrips(t *testing.T) {
	doc := splashCatalog(t)
	legacy := compileSplash(t, doc)
	preset := doc.Presets[splashLayout]
	preset.Profiles = slices.Clone(preset.Profiles)
	software := doc.Engines[preset.Engine]
	software.Adapter = "splash/v2"
	doc.Engines[preset.Engine] = software
	for i := range preset.Profiles {
		config := *preset.Profiles[i].EngineConfig.Splash
		preset.Profiles[i].EngineConfig.Splash = &config
		preset.Profiles[i].EngineConfig.Kind = "splash/v2"
		preset.Profiles[i].EngineConfig.Splash.Kind = "splash/v2"
	}
	doc.Presets[splashLayout] = preset
	locked := compileSplash(t, doc)
	if catalog.SameExecution(legacy, locked) {
		t.Fatal("changed native interface did not invalidate execution")
	}
	raw, err := json.Marshal(locked)
	if err != nil {
		t.Fatal(err)
	}
	var round catalog.Lock
	if err := json.Unmarshal(raw, &round); err != nil {
		t.Fatal(err)
	}
	projection, err := round.Projections()
	if err != nil {
		t.Fatal(err)
	}
	encoded, err := yaml.Marshal(projection.Manifest)
	if err != nil {
		t.Fatal(err)
	}
	m, err := manifest.Parse(encoded)
	if err != nil {
		t.Fatal(err)
	}
	if m.Layouts[splashLayout].Splash.Adapter != "splash/v2" {
		t.Fatal("source adapter was lost in the manifest")
	}
	bundle, err := render.Build(render.Inputs{StartPort: 10001, Manifest: m, Lock: projection.Artifacts, Mode: locked.Preset, Root: "/temper path"})
	if err != nil {
		t.Fatal(err)
	}
	var native []string
	for _, file := range bundle.Artifacts {
		if file.Path != "runtime/requirements.json" {
			continue
		}
		requirements, err := runtimeconfig.Parse(file.Data)
		if err != nil {
			t.Fatal(err)
		}
		for _, requirement := range requirements.Requirements {
			if requirement.Role == "engine" {
				native = requirement.Arguments
			}
			if requirement.Role == "frontend" && !slices.Contains(requirement.Arguments, "--max-cache-disk") {
				t.Fatal("source frontend omitted the SSD cache policy")
			}
		}
	}
	if len(native) != 5 || native[0] != "serve-native" || strings.HasSuffix(native[1], "/target") || native[4] != "0" {
		t.Fatalf("source engine needs one assembly root and disabled SSD cache: %q", native)
	}
	old, err := legacy.Projections()
	if err != nil {
		t.Fatal(err)
	}
	if old.Manifest.Layouts[splashLayout].Splash.Adapter != "" {
		t.Fatal("legacy manifest acquired a new adapter field")
	}
}

func splashCatalog(t *testing.T) catalog.Document {
	t.Helper()
	raw, err := os.ReadFile("../testfixture/testdata/catalog.json")
	if err != nil {
		t.Fatal(err)
	}
	doc, err := catalog.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	return doc
}

func compileSplash(t *testing.T, doc catalog.Document) catalog.Lock {
	t.Helper()
	lock, err := catalog.CompilePreset(doc, splashLayout, 0, 32768, doc.Runtime.Router.Target)
	if err != nil {
		t.Fatal(err)
	}
	return lock
}

func TestSplashSelectionCarriesExactSidecarAndOfflineRuntime(t *testing.T) {
	doc := splashCatalog(t)
	locked := compileSplash(t, doc)
	if len(locked.Records.Artifacts) != 2 || len(locked.Records.Engines) != 1 || doc.Presentation.PresetOrder[0] != splashLayout {
		t.Fatal("incomplete or misordered Splash composition")
	}
	raw, err := json.Marshal(locked)
	if err != nil {
		t.Fatal(err)
	}
	// Public locks use canonical encoding; inspect the derived projection through
	// both serializers to catch omissions in the tagged engine configuration.
	var round catalog.Lock
	if err := json.Unmarshal(raw, &round); err != nil {
		t.Fatal(err)
	}
	if err := round.Validate(); err != nil {
		t.Fatal(err)
	}
	projection, err := round.Projections()
	if err != nil {
		t.Fatal(err)
	}
	entry := projection.Artifacts.Entries[splashLayout]
	if entry.Draft == nil || entry.Draft.Repo != "incoai/Qwen3.8-27B-DFlash2" || len(entry.Draft.Files) != 2 {
		t.Fatal(entry)
	}
	encoded, err := yaml.Marshal(projection.Manifest)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := manifest.Parse(encoded); err != nil {
		t.Fatal(err)
	}
	bundle, err := render.Build(render.Inputs{StartPort: 10001, Manifest: projection.Manifest, Lock: projection.Artifacts, Mode: locked.Preset, Root: "/temper path"})
	if err != nil {
		t.Fatal(err)
	}
	var config, requirements string
	for _, file := range bundle.Artifacts {
		if file.Path == "llama-swap/config.yaml" {
			config = string(file.Data)
		}
		if file.Path == "runtime/requirements.json" {
			requirements = string(file.Data)
		}
	}
	for _, expected := range []string{"python3.13", "HF_HUB_OFFLINE=1", "SPLASH_WEIGHT_CACHE=", "--no-webui", `"seed?": 17`, `"top_k?": 20`, "healthCheckTimeout: 660"} {
		if !strings.Contains(config, expected) {
			t.Errorf("missing %q in config", expected)
		}
	}
	for _, expected := range []string{`"role": "frontend"`, `"role": "engine"`, `"relative_executable": "engine/splash"`, "serve-native"} {
		if !strings.Contains(requirements, expected) {
			t.Errorf("missing %q in requirements", expected)
		}
	}
	if strings.Contains(config, "llama-server") || strings.Contains(config, "install/launcher") || strings.Contains(config, "--draft-model") {
		t.Fatal("render used a mutable resolver or another engine")
	}
}

func TestSplashDraftChangesInvalidateCompositionButLeaveTargetIdentity(t *testing.T) {
	doc := splashCatalog(t)
	before := compileSplash(t, doc)
	draft := doc.Artifacts["qwen3.8-27b-dflash2"]
	draft.Files = slices.Clone(draft.Files)
	draft.Files[1].SHA256 = strings.Repeat("a", 64)
	doc.Artifacts["qwen3.8-27b-dflash2"] = draft
	after := compileSplash(t, doc)
	if catalog.SameExecution(before, after) {
		t.Fatal("draft update did not invalidate execution")
	}
	p1, _ := before.Projections()
	p2, _ := after.Projections()
	e1, e2 := p1.Artifacts.Entries[splashLayout], p2.Artifacts.Entries[splashLayout]
	if e1.Digest() == e2.Digest() || e1.Files[0] != e2.Files[0] {
		t.Fatal("draft identity was lost or target identity changed")
	}
}

func TestSplashContextChangesReuseInstalledSoftware(t *testing.T) {
	doc := splashCatalog(t)
	baseline := compileSplash(t, doc)
	projection, err := baseline.Projections()
	if err != nil {
		t.Fatal(err)
	}
	want, err := projection.Software.SemanticDigest()
	if err != nil {
		t.Fatal(err)
	}
	for _, window := range []int{16384, 65536} {
		candidate, err := catalog.CompilePreset(doc, splashLayout, 0, window, doc.Runtime.Router.Target)
		if err != nil {
			t.Fatal(err)
		}
		if catalog.SameExecution(candidate, baseline) {
			t.Fatal("context change did not change execution identity")
		}
		material, err := candidate.Projections()
		if err != nil {
			t.Fatal(err)
		}
		got, err := material.Software.SemanticDigest()
		if err != nil {
			t.Fatal(err)
		}
		if got != want {
			t.Fatalf("Splash context %d invalidated unchanged installed software", window)
		}
	}
}

func TestSplashRejectsMixedEngineFieldsAndMissingDraft(t *testing.T) {
	for _, mutate := range []func(*catalog.Document){
		func(d *catalog.Document) {
			l := d.Presets[splashLayout]
			l.Profiles[0].EngineConfig.Parallel = 1
			d.Presets[splashLayout] = l
		},
		func(d *catalog.Document) {
			l := d.Presets[splashLayout]
			l.Speculation.DraftArtifact = ""
			d.Presets[splashLayout] = l
		},
		func(d *catalog.Document) {
			l := d.Presets[splashLayout]
			l.RequestDefaults.Sampling.TopK = new(33)
			d.Presets[splashLayout] = l
		},
		func(d *catalog.Document) {
			l := d.Presets[splashLayout]
			l.Speculation.MaxDraftTokens = 8
			d.Presets[splashLayout] = l
		},
	} {
		doc := splashCatalog(t)
		mutate(&doc)
		if err := doc.Validate(); err == nil {
			t.Fatal("invalid Splash composition accepted")
		}
	}
	raw, _ := os.ReadFile("../testfixture/testdata/catalog.json")
	raw = []byte(strings.Replace(string(raw), `"kind": "splash/v1",`, `"kind": "splash/v1", "gpu_layers": 99,`, 1))
	if _, err := catalog.Parse(raw); err == nil {
		t.Fatal("unknown Splash config field accepted")
	}
}

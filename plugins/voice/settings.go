package voice

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"

	"github.com/usually-broken/lola/core/registry/config"
)

// Settings are the voice settings, kept in the plugins-settings section of lola.yaml.
//
// One file rather than three env vars and no settings screen: the endpoint, the model,
// the voice and the colour of the ball are all the same decision — what voice mode
// sounds and looks like — and they belong where a person can change them.
type Settings struct {
	// Endpoint is the speech endpoint. Any OpenAI-shaped /audio/speech will do, so this
	// is not tied to running a model locally.
	Endpoint string `json:"endpoint"`
	Model    string `json:"model"`
	Voice    string `json:"voice"`

	// The ball. Core is the middle, cloud is the white (or not white) drifting through
	// it, rim is the edge.
	// The ear. Empty means "not configured yet", which is said plainly when somebody tries
	// to use it rather than being invented.
	ListenURL   string `json:"listenUrl"`
	ListenModel string `json:"listenModel"`
	ListenKey   string `json:"listenKey"`

	OrbCore  string `json:"orbCore"`
	OrbCloud string `json:"orbCloud"`
	OrbRim   string `json:"orbRim"`
}

// DefaultSettings are what somebody who has changed nothing gets: a local model and a
// blue sky.
func DefaultSettings() Settings {
	return Settings{
		Endpoint: "http://127.0.0.1:11434/v1/audio/speech",
		Model:    "phonon",
		Voice:    "Everly",
		OrbCore:  "#6ba6e8",
		OrbCloud: "#ffffff",
		OrbRim:   "rgba(255,255,255,0.55)",
	}
}

// fromConfig reads this plugin's section of plugins-settings, with anything it
// does not mention left at its default. The section is the truth; the defaults
// fill the gaps.
//
// Keys are lowercase because the config keeps them that way: one spelling in the
// file, one spelling in the code that reads it.
func fromConfig(in map[string]any) Settings {
	out := DefaultSettings()
	if in == nil {
		return out
	}
	str := func(key string, into *string) {
		if v, ok := in[key].(string); ok && v != "" {
			*into = v
		}
	}
	str("endpoint", &out.Endpoint)
	str("model", &out.Model)
	str("voice", &out.Voice)
	str("listenurl", &out.ListenURL)
	str("listenmodel", &out.ListenModel)
	str("listenkey", &out.ListenKey)
	str("orbcore", &out.OrbCore)
	str("orbcloud", &out.OrbCloud)
	str("orbrim", &out.OrbRim)
	return out
}

// toConfig turns settings back into what plugins-settings should say. Every key
// is written, so the file ends up describing the whole of what is in force.
func toConfig(s Settings) map[string]any {
	return map[string]any{
		"endpoint":    s.Endpoint,
		"model":       s.Model,
		"voice":       s.Voice,
		"listenurl":   s.ListenURL,
		"listenmodel": s.ListenModel,
		"listenkey":   s.ListenKey,
		"orbcore":     s.OrbCore,
		"orbcloud":    s.OrbCloud,
		"orbrim":      s.OrbRim,
	}
}

// current is the settings in force: what the interface last saved, else what
// lola.yaml says, else the defaults. There is no file of its own to fall back to.
func (p *Plugin) current() Settings {
	p.mu.Lock()
	if p.over != nil {
		out := *p.over
		p.mu.Unlock()
		return out
	}
	cfg := p.cfg
	p.mu.Unlock()

	return fromConfig(cfg)
}

// save writes a change to lola.yaml and takes it into force at once.
//
// Both halves matter. Writing only the file leaves the running harness on the old
// settings until a restart, so a click appears to work and then quietly does not.
// Writing only memory loses the change on restart. So: the file first, through the
// writer that refuses to leave a file that does not parse, and memory second, only
// once the file is safely in place.
func (p *Plugin) save(s Settings) error {
	p.mu.Lock()
	path := p.configPath
	p.mu.Unlock()

	// A harness started without a config file has nowhere to write. That is not a
	// failure: the change still takes effect for this run.
	if path != "" {
		existing, err := os.ReadFile(path)
		if err != nil {
			return fmt.Errorf("voice: read %s: %w", path, err)
		}

		updated := existing
		for key, value := range toConfig(s) {
			updated, err = config.SetPluginSetting(updated, "voice", key, value)
			if err != nil {
				return fmt.Errorf("voice: %w", err)
			}
		}
		if err := config.SaveSettings(path, updated); err != nil {
			return fmt.Errorf("voice: %w", err)
		}
	}

	p.mu.Lock()
	p.over = &s
	p.cfg = toConfig(s)
	p.mu.Unlock()
	return nil
}

// SettingsPathRoute is where the settings screen reads and writes.
const SettingsPathRoute = "/api/voice/settings"

// SettingsScript wires the section's controls, served so the section can bring its own
// behaviour the way it brings its own markup.
const SettingsScript = "/api/voice/settings.js"

// settingsSection is the panel: what voice mode is, and what it looks like.
const settingsSection = `<style>
  .voice-grid { display: grid; gap: 10px; }
</style>
<h2>Voice</h2>
<p class="intro">What reads your replies aloud, and what the ball looks like while it listens.</p>

<div class="field">
  <div class="label">Speech endpoint</div>
  <div class="why">Any OpenAI-shaped <code>/audio/speech</code>. Local by default; a hosted service works too.</div>
  <input id="voiceEndpoint" type="text" spellcheck="false" placeholder="http://127.0.0.1:11434/v1/audio/speech">
</div>

<div class="field">
  <div class="label">Model</div>
  <div class="why">The speech model at that endpoint.</div>
  <input id="voiceModel" type="text" spellcheck="false" placeholder="phonon">
</div>

<div class="field">
  <div class="label">Voice</div>
  <div class="why">Which voice it speaks in.</div>
  <input id="voiceName" type="text" spellcheck="false" placeholder="Everly">
</div>

<div class="field">
  <div class="label">Transcription endpoint</div>
  <div class="why">Where recordings go to be turned into text. Any OpenAI-shaped <code>/audio/transcriptions</code>. Empty means voice mode has no ear.</div>
  <input id="voiceListenUrl" type="text" spellcheck="false" placeholder="https://api.example.com/v1">
</div>

<div class="field">
  <div class="label">Transcription model</div>
  <div class="why">The model at that endpoint, sent with each recording.</div>
  <input id="voiceListenModel" type="text" spellcheck="false" placeholder="whisper-large-v3">
</div>

<div class="field">
  <div class="label">Ball</div>
  <div class="why">The middle, the cloud drifting through it, and the rim.</div>
  <div class="voice-grid" style="grid-template-columns: repeat(3, minmax(0, 1fr));">
    <label class="why">Core <input id="voiceOrbCore" type="text" spellcheck="false" placeholder="#6ba6e8"></label>
    <label class="why">Cloud <input id="voiceOrbCloud" type="text" spellcheck="false" placeholder="#ffffff"></label>
    <label class="why">Rim <input id="voiceOrbRim" type="text" spellcheck="false" placeholder="rgba(255,255,255,0.55)"></label>
  </div>
</div>

<div class="field">
  <button id="voiceSave" type="button">Save voice settings</button>
  <span id="voiceNote" class="why"></span>
</div>

<script src="/api/voice/settings.js?v=3"></script>`

// settingsHandler reads and writes the file.
func (p *Plugin) settingsHandler(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(p.current())

	case http.MethodPost:
		var ask Settings
		if err := json.NewDecoder(r.Body).Decode(&ask); err != nil {
			http.Error(w, "voice: "+err.Error(), http.StatusBadRequest)
			return
		}
		if err := p.save(ask); err != nil {
			http.Error(w, "voice: "+err.Error(), http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]bool{"saved": true})

	default:
		http.Error(w, "voice: GET or POST", http.StatusMethodNotAllowed)
	}
}

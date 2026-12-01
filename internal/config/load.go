package config

import (
	"encoding/json/jsontext"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/phillarmonic/lspdev/internal/clientprofile"
	"github.com/phillarmonic/lspdev/internal/errclass"
)

// Find walks up from dir and returns the first lspdev.toml or
// .lspdev.toml, or "" when there is none.
func Find(dir string) string {
	for {
		for _, name := range FileNames {
			p := filepath.Join(dir, name)
			if st, err := os.Stat(p); err == nil && !st.IsDir() {
				return p
			}
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return ""
		}
		dir = parent
	}
}

// Load reads and validates the config file at path.
func Load(path string) (*File, error) {
	data, err := os.ReadFile(path) //nolint:gosec // G304: the path comes from --config or a walk up from the working directory
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil, &Error{Path: path, Msg: "file not found"}
		}
		return nil, errclass.Usage{Err: err, Msg: "config: read " + path}
	}
	f, err := Parse(path, string(data))
	if err != nil {
		return nil, err
	}
	return f, f.validate()
}

// Profile returns the named profile, or the default one when name is
// empty: default_profile, or the only profile in the file.
func (f *File) Profile(name string) (Profile, error) {
	if name == "" {
		name = f.Default
	}
	if name == "" {
		if len(f.Profiles) != 1 {
			return Profile{}, &Error{Path: f.Path, Msg: "several profiles and no default_profile; pick one with --profile"}
		}
		for n := range f.Profiles {
			name = n
		}
	}
	p, ok := f.Profiles[name]
	if !ok {
		return Profile{}, &Error{Path: f.Path, Msg: fmt.Sprintf("no profile %q; profiles: %s", name, strings.Join(f.names(), ", "))}
	}
	return p, nil
}

func (f *File) names() []string {
	out := make([]string, 0, len(f.Profiles))
	for n := range f.Profiles {
		out = append(out, n)
	}
	slices.Sort(out)
	return out
}

func (f *File) validate() error {
	if f.Version != 0 && f.Version != 1 {
		return &Error{Path: f.Path, Msg: fmt.Sprintf("version %d is not supported; this lspdev reads version 1", f.Version)}
	}
	if f.Default != "" {
		if _, ok := f.Profiles[f.Default]; !ok {
			return &Error{Path: f.Path, Msg: fmt.Sprintf("default_profile %q names no profile", f.Default)}
		}
	}
	for _, name := range f.names() {
		if err := f.Profiles[name].validate(); err != nil {
			return &Error{Path: f.Path, Msg: fmt.Sprintf("profile %s: %v", name, err)}
		}
	}
	return nil
}

func (p Profile) validate() error {
	switch p.Transport {
	case "", TransportStdio, TransportListen:
		if len(p.Command) == 0 {
			return errors.New("command is required")
		}
	case TransportTCP:
		if p.Address == "" {
			return errors.New("transport tcp needs address = \"host:port\"")
		}
	default:
		return fmt.Errorf("unknown transport %q; use stdio, tcp, or listen", p.Transport)
	}
	if p.Spec != "" && !slices.Contains([]string{"3.17", "3.18"}, p.Spec) {
		return fmt.Errorf("spec %q is not supported; use 3.17 or 3.18", p.Spec)
	}
	if p.Client != "" && !slices.Contains(clientprofile.Names(), p.Client) {
		return fmt.Errorf("unknown client_profile %q; profiles: %s", p.Client, strings.Join(clientprofile.Names(), ", "))
	}
	if p.Timeout != "" {
		if _, err := time.ParseDuration(p.Timeout); err != nil {
			return fmt.Errorf("timeout %q is not a duration such as 30s", p.Timeout)
		}
	}
	if p.Settings != "" && p.SettingsFile != "" {
		return errors.New("set settings or settings_file, not both")
	}
	if p.InitOptions != "" && p.InitOptionsFile != "" {
		return errors.New("set init_options or init_options_file, not both")
	}
	for key, s := range map[string]string{"settings": p.Settings, "init_options": p.InitOptions} {
		if s != "" && !jsontext.Value(s).IsValid() {
			return fmt.Errorf("%s is not valid JSON", key)
		}
	}
	return nil
}

// Resolve makes the profile's relative paths absolute against the
// directory holding the config file.
func (f *File) Resolve(p Profile) Profile {
	base := filepath.Dir(f.Path)
	abs := func(s string) string {
		if s == "" || filepath.IsAbs(s) {
			return s
		}
		return filepath.Join(base, s)
	}
	p.Cwd = abs(p.Cwd)
	if p.Cwd == "" {
		p.Cwd = base
	}
	p.Root = abs(p.Root)
	p.SettingsFile = abs(p.SettingsFile)
	p.InitOptionsFile = abs(p.InitOptionsFile)
	return p
}

// JSON returns the inline value, or reads file; "" and "" give nil.
func JSON(inline, file string) (jsontext.Value, error) {
	if file == "" {
		if inline == "" {
			return nil, nil
		}
		return jsontext.Value(inline), nil
	}
	b, err := os.ReadFile(file) //nolint:gosec // G304: the path is configuration
	if err != nil {
		return nil, errclass.Usage{Err: err, Msg: "read " + file}
	}
	v := jsontext.Value(b)
	if !v.IsValid() {
		return nil, errclass.Usage{Msg: file + " is not valid JSON"}
	}
	return v, nil
}

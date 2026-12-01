package config

import (
	"errors"
	"fmt"
	"strings"

	"github.com/phillarmonic/lspdev/internal/errclass"
)

// Error is a problem in a config file. It exits with the usage class.
type Error struct {
	Path string
	Msg  string
	Line int
}

func (e *Error) Error() string {
	if e.Line > 0 {
		return fmt.Sprintf("config %s:%d: %s", e.Path, e.Line, e.Msg)
	}
	return fmt.Sprintf("config %s: %s", e.Path, e.Msg)
}

// ExitClass makes a config problem a usage error.
func (e *Error) ExitClass() int { return errclass.ExitUsage }

// Parse reads the text of a config file. path is used in errors and as
// File.Path.
func Parse(path, data string) (*File, error) {
	f := &File{Path: path, Profiles: map[string]Profile{}}
	var profile, section string
	for i, raw := range strings.Split(data, "\n") {
		line := strings.TrimSpace(raw)
		if line == "" || line[0] == '#' {
			continue
		}
		var err error
		if line[0] == '[' {
			profile, section, err = parseTable(line)
			if err == nil {
				p := f.Profiles[profile]
				p.Name = profile
				f.Profiles[profile] = p
			}
		} else {
			err = f.assign(profile, section, line)
		}
		if err != nil {
			return nil, &Error{Path: path, Line: i + 1, Msg: err.Error()}
		}
	}
	return f, nil
}

func parseTable(line string) (profile, section string, err error) {
	body, rest, ok := strings.Cut(line[1:], "]")
	if !ok || trailing(rest) != nil {
		return "", "", errors.New("invalid table header")
	}
	parts := strings.Split(strings.TrimSpace(body), ".")
	if parts[0] != "profiles" || len(parts) < 2 || len(parts) > 3 || parts[1] == "" {
		return "", "", errors.New("tables are [profiles.NAME], [profiles.NAME.env], or [profiles.NAME.budgets]")
	}
	if len(parts) == 3 {
		if parts[2] != "env" && parts[2] != "budgets" {
			return "", "", fmt.Errorf("unknown profile table %q; the sub-tables are env and budgets", parts[2])
		}
		return parts[1], parts[2], nil
	}
	return parts[1], "", nil
}

func (f *File) assign(profile, section, line string) error {
	key, v, err := splitAssign(line)
	if err != nil {
		return err
	}
	if profile == "" {
		return f.top(key, v)
	}
	p := f.Profiles[profile]
	switch section {
	case "env":
		var sv string
		if sv, err = str(key, v); err == nil {
			if p.Env == nil {
				p.Env = map[string]string{}
			}
			p.Env[key] = sv
		}
	case "budgets":
		// A method name has a slash, so a budget key may be quoted.
		key = strings.Trim(key, `"'`)
		var sv string
		if sv, err = str(key, v); err == nil {
			if p.Budgets == nil {
				p.Budgets = map[string]string{}
			}
			p.Budgets[key] = sv
		}
	default:
		err = p.set(key, v)
	}
	if err != nil {
		return err
	}
	f.Profiles[profile] = p
	return nil
}

func (f *File) top(key string, v value) error {
	switch key {
	case "version":
		if v.kind != kindInt {
			return wrongType(key, "an integer", v)
		}
		f.Version = v.n
	case "default_profile":
		s, err := str(key, v)
		if err != nil {
			return err
		}
		f.Default = s
	default:
		return fmt.Errorf("unknown key %q", key)
	}
	return nil
}

func (p *Profile) set(key string, v value) error {
	if key == "command" {
		if v.kind != kindArray {
			return errors.New("command must be an argv array, such as [\"gopls\", \"serve\"]")
		}
		p.Command = v.arr
		return nil
	}
	fields := map[string]*string{
		"cwd": &p.Cwd, "transport": &p.Transport, "address": &p.Address,
		"spec": &p.Spec, "client_profile": &p.Client, "root": &p.Root,
		"timeout": &p.Timeout, "settings": &p.Settings, "settings_file": &p.SettingsFile,
		"init_options": &p.InitOptions, "init_options_file": &p.InitOptionsFile,
	}
	dst, ok := fields[key]
	if !ok {
		return fmt.Errorf("unknown profile key %q", key)
	}
	s, err := str(key, v)
	if err != nil {
		return err
	}
	*dst = s
	return nil
}

func str(key string, v value) (string, error) {
	if v.kind != kindString {
		return "", wrongType(key, "a string", v)
	}
	return v.str, nil
}

func wrongType(key, want string, v value) error {
	return fmt.Errorf("%s must be %s, not %s", key, want, v.describe())
}

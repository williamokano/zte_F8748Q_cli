package main

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/spf13/cobra"
	"github.com/spf13/viper"

	"github.com/williamokano/zte_F8748Q_cli/f8748q"
)

type loginFlags struct {
	config        string
	password      secretFlag
	passwordStdin bool
}

func (l *loginFlags) register(root *cobra.Command) {
	flags := root.PersistentFlags()
	flags.StringVar(&l.config, "config", "", "config file (default "+defaultConfigPath()+")")
	flags.String("log-level", "info", "debug, info, warn or error")
	flags.String("host", "", "router address")
	flags.StringP("username", "u", "", "router username")
	addSecretFlag(flags, &l.password, "password", "p", "router password as -pVALUE or --password=VALUE; without a value, ask for it")
	flags.BoolVar(&l.passwordStdin, "password-stdin", false, "read the router password from standard input")
	root.MarkFlagsMutuallyExclusive("password", "password-stdin")
}

func defaultConfigPath() string {
	dir, err := os.UserConfigDir()
	if err != nil {
		return ""
	}
	return filepath.Join(dir, appName, "config.yaml")
}

// loadSettings combines flags, environment and config file.
func (a *app) loadSettings(cmd *cobra.Command) error {
	v := viper.New()
	v.SetEnvPrefix("ZTE")
	for _, key := range []string{"host", "username", "password", "log_level"} {
		if err := v.BindEnv(key); err != nil {
			return err
		}
	}
	for key, flag := range map[string]string{"host": "host", "username": "username", "log_level": "log-level"} {
		if err := v.BindPFlag(key, cmd.Flag(flag)); err != nil {
			return err
		}
	}
	file, err := a.readConfigFile(v)
	if err != nil {
		return err
	}
	if err := a.level.UnmarshalText([]byte(v.GetString("log_level"))); err != nil {
		return fmt.Errorf("invalid log level %q: use debug, info, warn or error", v.GetString("log_level"))
	}
	a.log.Debug("settings loaded", "command", cmd.CommandPath(), "config_file", file, "log_level", a.level.Level())
	a.settings = v
	return nil
}

// routerConfig returns the router login, asking for the password if needed.
func (a *app) routerConfig(ctx context.Context) (f8748q.Config, error) {
	v := a.settings
	cfg := f8748q.Config{Host: v.GetString("host"), Username: v.GetString("username"), Logger: a.log}
	var missing []string
	if cfg.Host == "" {
		missing = append(missing, "host")
	}
	if cfg.Username == "" {
		missing = append(missing, "username")
	}
	if len(missing) > 0 {
		return f8748q.Config{}, fmt.Errorf("router %s not set: use a flag, a ZTE_ variable or the config file (see --help)",
			strings.Join(missing, " and "))
	}

	var err error
	cfg.Password, err = a.routerPassword(ctx, v)
	if err == nil && cfg.Password == "" {
		err = errors.New("empty password")
	}
	if err != nil {
		return f8748q.Config{}, fmt.Errorf("router password: %w", err)
	}
	return cfg, nil
}

func (a *app) routerPassword(ctx context.Context, v *viper.Viper) (string, error) {
	switch flag := a.login.password; {
	case a.login.passwordStdin:
		a.log.Debug("reading router password from standard input")
		return readSecret(a.in)
	case flag.set && !flag.ask:
		a.log.Debug("using router password from flag")
		return flag.value, nil
	case !flag.ask && v.IsSet("password"):
		// Unquoted, YAML reads 0123 as a number and would change it.
		text, ok := v.Get("password").(string)
		if !ok {
			return "", errors.New("put it in quotes in the config file")
		}
		a.log.Debug("using router password from environment or config file")
		return text, nil
	}
	a.log.Debug("asking for router password")
	return a.prompt(ctx, "Router password")
}

// readConfigFile returns the path it read, or "" if there is no file.
func (a *app) readConfigFile(v *viper.Viper) (string, error) {
	path, explicit := a.login.config, a.login.config != ""
	if !explicit {
		path = defaultConfigPath()
	}
	if path == "" {
		return "", nil
	}
	info, err := os.Stat(path)
	if errors.Is(err, fs.ErrNotExist) && !explicit {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("config file: %w", err)
	}
	v.SetConfigFile(path)
	if err := v.ReadInConfig(); err != nil {
		return "", fmt.Errorf("config file %s: %w", path, err)
	}
	// Windows has no such permission bits.
	if runtime.GOOS != "windows" && v.InConfig("password") && info.Mode().Perm()&0o077 != 0 {
		a.log.Warn("other users can access the config file, which has a password: run chmod 600 on it", "path", path)
	}
	return path, nil
}

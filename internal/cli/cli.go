package cli

import (
	"context"
	"errors"
	"fmt"
	"net"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"net-copy/internal/config"
	"net-copy/internal/daemon"
	"net-copy/internal/discovery"
	"net-copy/internal/transfer"
)

const usage = `Usage:
  ncp <src> <device>:<remote-path> [--force]
  ncp daemon run|start|stop|status [--background] [--listen host:port]
  ncp pair-code [--ttl 5m]
  ncp pair <device-or-host:port> --code <code> [--as <alias>]
  ncp diag <device-or-host:port>
  ncp devices
  ncp devices add <alias> <host:port>   # static address hint, still requires ncp pair
  ncp unpair <alias>
  ncp config get|set <key> [value]

Examples:
  ncp daemon start --background
  ncp pair-code
  ncp pair laptop.local:57291 --code XXXX-XXXX-XXXX --as laptop
  ncp ./report.pdf laptop:~/report.pdf
`

func Run(args []string) error {
	if len(args) == 0 {
		fmt.Print(usage)
		return nil
	}

	switch args[0] {
	case "-h", "--help", "help":
		fmt.Print(usage)
		return nil
	case "daemon":
		return runDaemon(args[1:])
	case "autostart":
		return runAutostart(args[1:])
	case "pair-code":
		return runPairCode(args[1:])
	case "pair":
		return runPair(args[1:])
	case "diag":
		return runDiag(args[1:])
	case "devices":
		return runDevices(args[1:])
	case "unpair":
		return runUnpair(args[1:])
	case "config":
		return runConfig(args[1:])
	default:
		return runCopy(args)
	}
}

func runDaemon(args []string) error {
	if len(args) == 0 {
		return errors.New("missing daemon action")
	}

	action := args[0]
	flags := parseFlags(args[1:])
	listen := flags.value("listen")

	switch action {
	case "run":
		return daemon.Run(context.Background(), daemon.Options{Listen: listen})
	case "start":
		if flags.has("background") {
			return daemon.StartBackground(listen)
		}
		return daemon.StartBackground(listen)
	case "stop":
		return daemon.Stop()
	case "status":
		status, err := daemon.Status()
		if err != nil {
			return err
		}
		fmt.Println(status)
		return nil
	default:
		return fmt.Errorf("unknown daemon action %q", action)
	}
}

func runAutostart(args []string) error {
	if len(args) != 1 {
		return errors.New("usage: ncp autostart enable|disable|status")
	}
	switch args[0] {
	case "enable":
		return daemon.EnableAutostart()
	case "disable":
		return daemon.DisableAutostart()
	case "status":
		status, err := daemon.AutostartStatus()
		if err != nil {
			return err
		}
		fmt.Println(status)
		return nil
	default:
		return fmt.Errorf("unknown autostart action %q", args[0])
	}
}

func runPairCode(args []string) error {
	flags := parseFlags(args)
	ttl := 5 * time.Minute
	if raw := flags.value("ttl"); raw != "" {
		parsed, err := time.ParseDuration(raw)
		if err != nil {
			return fmt.Errorf("invalid ttl: %w", err)
		}
		ttl = parsed
	}

	store, err := config.LoadStore()
	if err != nil {
		return err
	}
	code, expires, err := store.CreatePairingCode(ttl)
	if err != nil {
		return err
	}
	if status, _ := daemon.Status(); strings.HasPrefix(status, "stopped") || strings.HasPrefix(status, "stale") {
		if err := daemon.StartBackground(""); err != nil {
			fmt.Printf("Warning: daemon is not running and could not be started: %v\n", err)
		}
	}
	fmt.Printf("Pairing code: %s\nExpires: %s\n", code, expires.Format(time.RFC3339))
	return nil
}

func runPair(args []string) error {
	if len(args) == 0 {
		return errors.New("missing device name or host:port")
	}
	target := args[0]
	flags := parseFlags(args[1:])
	code := flags.value("code")
	if code == "" {
		return errors.New("missing --code")
	}

	alias := flags.value("as")
	if alias == "" {
		alias = sanitizeAlias(target)
	}

	store, err := config.LoadStore()
	if err != nil {
		return err
	}

	info, err := discovery.Resolve(context.Background(), store, target)
	if err != nil {
		return err
	}

	paired, err := transfer.Pair(context.Background(), info.Addr, code)
	if err != nil {
		return err
	}

	if err := store.UpsertDevice(config.Device{
		Alias:       alias,
		Name:        paired.Name,
		Addr:        info.Addr,
		DeviceID:    paired.DeviceID,
		Fingerprint: paired.Fingerprint,
		PublicKey:   paired.PublicKey,
		PairedAt:    time.Now(),
	}); err != nil {
		return err
	}

	fmt.Printf("Paired %s as %s at %s\n", paired.Name, alias, info.Addr)
	return nil
}

func runDiag(args []string) error {
	if len(args) != 1 {
		return errors.New("usage: ncp diag <device-or-host:port>")
	}
	store, err := config.LoadStore()
	if err != nil {
		return err
	}
	info, err := discovery.Resolve(context.Background(), store, args[0])
	if err != nil {
		return err
	}
	report, err := transfer.Diag(context.Background(), info.Addr)
	if err != nil {
		return err
	}
	fmt.Print(report)
	return nil
}

func runDevices(args []string) error {
	store, err := config.LoadStore()
	if err != nil {
		return err
	}

	if len(args) > 0 && args[0] == "add" {
		if len(args) != 3 {
			return errors.New("usage: ncp devices add <alias> <host:port>")
		}
		if _, _, err := net.SplitHostPort(args[2]); err != nil {
			return fmt.Errorf("invalid address %q: %w", args[2], err)
		}
		return store.UpsertDevice(config.Device{
			Alias:    args[1],
			Name:     args[1],
			Addr:     args[2],
			PairedAt: time.Now(),
		})
	}
	if len(args) != 0 {
		return fmt.Errorf("unknown devices action %q", args[0])
	}

	devices := store.Config.Devices
	sort.Slice(devices, func(i, j int) bool { return devices[i].Alias < devices[j].Alias })
	if len(devices) == 0 {
		fmt.Println("No paired devices.")
		return nil
	}
	for _, d := range devices {
		fmt.Printf("%-16s %-24s %-22s %s\n", d.Alias, d.Name, d.Addr, d.DeviceID)
	}
	return nil
}

func runUnpair(args []string) error {
	if len(args) != 1 {
		return errors.New("usage: ncp unpair <alias>")
	}
	store, err := config.LoadStore()
	if err != nil {
		return err
	}
	return store.RemoveDevice(args[0])
}

func runConfig(args []string) error {
	if len(args) < 1 {
		return errors.New("usage: ncp config get|set <key> [value]")
	}
	store, err := config.LoadStore()
	if err != nil {
		return err
	}
	switch args[0] {
	case "get":
		if len(args) != 2 {
			return errors.New("usage: ncp config get <key>")
		}
		value, ok := store.Get(args[1])
		if !ok {
			return fmt.Errorf("unknown config key %q", args[1])
		}
		fmt.Println(value)
		return nil
	case "set":
		if len(args) != 3 {
			return errors.New("usage: ncp config set <key> <value>")
		}
		return store.Set(args[1], args[2])
	default:
		return fmt.Errorf("unknown config action %q", args[0])
	}
}

func runCopy(args []string) error {
	flags := parseFlags(args)
	positionals := flags.positionals
	if len(positionals) != 2 {
		return errors.New("usage: ncp <src> <device>:<remote-path> [--force]")
	}

	src := positionals[0]
	deviceAlias, remotePath, err := transfer.SplitRemote(positionals[1])
	if err != nil {
		return err
	}
	absSrc, err := filepath.Abs(src)
	if err != nil {
		return err
	}

	store, err := config.LoadStore()
	if err != nil {
		return err
	}
	device, ok := store.FindDevice(deviceAlias)
	if !ok {
		return fmt.Errorf("unknown device %q; run ncp devices or ncp pair first", deviceAlias)
	}
	if device.DeviceID == "" || device.PublicKey == "" {
		return fmt.Errorf("device %q has only a static address hint; run ncp pair %s --code <code> --as %s first", deviceAlias, device.Addr, deviceAlias)
	}

	result, err := transfer.Copy(context.Background(), device, absSrc, remotePath, flags.has("force"))
	if err != nil {
		return err
	}
	fmt.Printf("Copied %d files, %d bytes to %s:%s\n", result.Files, result.Bytes, deviceAlias, remotePath)
	return nil
}

type parsedFlags struct {
	positionals []string
	values      map[string]string
	bools       map[string]bool
}

func parseFlags(args []string) parsedFlags {
	out := parsedFlags{values: map[string]string{}, bools: map[string]bool{}}
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if !strings.HasPrefix(arg, "--") {
			out.positionals = append(out.positionals, arg)
			continue
		}
		key, value, hasValue := strings.Cut(strings.TrimPrefix(arg, "--"), "=")
		if hasValue {
			out.values[key] = value
			continue
		}
		if i+1 < len(args) && !strings.HasPrefix(args[i+1], "--") && flagTakesValue(key) {
			out.values[key] = args[i+1]
			i++
			continue
		}
		out.bools[key] = true
	}
	return out
}

func (f parsedFlags) value(key string) string { return f.values[key] }
func (f parsedFlags) has(key string) bool     { return f.bools[key] }

func flagTakesValue(key string) bool {
	switch key {
	case "code", "as", "ttl", "listen", "pid-file", "log-file":
		return true
	default:
		return false
	}
}

func sanitizeAlias(raw string) string {
	raw = strings.TrimSpace(raw)
	if host, _, err := net.SplitHostPort(raw); err == nil {
		raw = host
	}
	raw = strings.TrimSuffix(raw, ".local")
	raw = strings.NewReplacer(":", "-", "/", "-", "\\", "-", " ", "-").Replace(raw)
	if raw == "" {
		return "device"
	}
	return raw
}

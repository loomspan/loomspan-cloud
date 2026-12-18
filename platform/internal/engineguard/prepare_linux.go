package engineguard

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"golang.org/x/sys/unix"
	"net/netip"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
)

const (
	base     = "/var/lib/rancher/k3s/"
	dir      = base + "agent/etc/loomspan-guard"
	rulePath = dir + "/guard.nft"
	conf     = dir + "/net.d"
	plugin   = base + "data/cni/" + Handler
	template = base + "agent/etc/containerd/config-v3.toml.tmpl"
	block    = `
# managed by loomspan-guard v1
[plugins.'io.containerd.cri.v1.runtime'.containerd.runtimes.'loomspan-guard']
  runtime_type = "io.containerd.runc.v2"
  cni_conf_dir = "` + conf + `"
[plugins.'io.containerd.cri.v1.runtime'.containerd.runtimes.'loomspan-guard'.options]
  SystemdCgroup = `
)

func trusted(path string, missing bool) error {
	if !filepath.IsAbs(path) || filepath.Clean(path) != path {
		return errors.New("expected absolute trusted path")
	}
	for f := path; f != "/"; f = filepath.Dir(f) {
		info, e := os.Lstat(f)
		if missing && errors.Is(e, os.ErrNotExist) {
			continue
		}
		if e != nil {
			return e
		}
		if info.Sys().(*syscall.Stat_t).Uid != 0 || info.Mode()&022 != 0 || !(info.IsDir() || info.Mode().IsRegular()) {
			return fmt.Errorf("unsafe owner, mode or link at %s", f)
		}
	}
	return nil
}
func extend(old []byte, systemd bool) ([]byte, error) {
	text := string(old)
	if text == "" {
		text = `{{ template "base" . }}` + "\n"
	}
	if i := strings.Index(text, block); i >= 0 {
		if tail := text[i+len(block):]; tail != "true\n" && tail != "false\n" {
			return nil, errors.New("modified managed runtime block")
		}
		text = text[:i]
	}
	if strings.Contains(text, Handler) || !strings.Contains(text, `{{ template "base" . }}`) {
		return nil, errors.New("conflicting K3s containerd template")
	}
	return []byte(fmt.Sprintf("%s%s%t\n", text, block, systemd)), nil
}
func chain(raw []byte, revision string) ([]byte, error) {
	var cfg map[string]any
	if !uniqueFields(raw) || json.Unmarshal(raw, &cfg) != nil || cfg["cniVersion"] != "1.0.0" {
		return nil, errors.New("require K3s Flannel CNI 1.0.0")
	}
	plugins, _ := cfg["plugins"].([]any)
	if len(plugins) == 0 {
		return nil, errors.New("empty Flannel chain")
	}
	for i, v := range plugins {
		item, _ := v.(map[string]any)
		if i == 0 && item["type"] != "flannel" || item["type"] == Handler {
			return nil, errors.New("unexpected Flannel chain")
		}
	}
	cfg["plugins"] = append(plugins, map[string]string{"type": Handler, "revision": revision})
	return json.Marshal(cfg)
}
func atomicWrite(path string, b []byte, mode os.FileMode) error {
	f, e := os.CreateTemp(filepath.Dir(path), ".guard-*")
	if e != nil {
		return e
	}
	defer os.Remove(f.Name())
	if _, e = f.Write(b); e == nil {
		e = f.Chmod(mode)
	}
	if e == nil {
		e = f.Sync()
	}
	if closeErr := f.Close(); e == nil {
		e = closeErr
	}
	if e != nil {
		return e
	}
	return os.Rename(f.Name(), path)
}
func inventory(p Profile, data []byte) error {
	var routes []struct{ Dst string }
	if json.Unmarshal(data, &routes) != nil || len(routes) == 0 {
		return errors.New("empty IPv4 inventory")
	}
	for _, r := range routes {
		if r.Dst == "default" {
			continue
		}
		if !strings.Contains(r.Dst, "/") {
			r.Dst += "/32"
		}
		v, e := netip.ParsePrefix(r.Dst)
		if e != nil || !p.Covers(v) {
			return fmt.Errorf("uncovered node address or route %s", r.Dst)
		}
	}
	return nil
}
func Prepare(path, checksum string) error {
	if os.Geteuid() != 0 || runtime.GOARCH != "amd64" && runtime.GOARCH != "arm64" {
		return errors.New("requires root on Linux amd64 or arm64")
	}
	for _, f := range []string{path, enter, ip, nft, base + "agent/etc/cni/net.d/10-flannel.conflist", base + "data/cni", filepath.Dir(template)} {
		if e := trusted(f, false); e != nil {
			return e
		}
	}
	bin, e := os.ReadFile("/proc/self/exe")
	if e != nil || Digest(bin) != checksum {
		return errors.New("helper checksum mismatch")
	}
	p, e := Read(path)
	if e != nil {
		return e
	}
	routes, e := exec.Command(ip, "-j", "-4", "route", "show", "table", "all").Output()
	if e != nil {
		return e
	}
	if e = inventory(p, routes); e != nil {
		return e
	}
	check := exec.Command(nft, "-c", "-f", "-")
	check.Stdin = bytes.NewReader(p.Rules())
	if e = check.Run(); e != nil {
		return fmt.Errorf("nft validation: %w", e)
	}
	lock, e := os.Open(filepath.Dir(template))
	if e != nil {
		return e
	}
	defer lock.Close()
	if e = unix.Flock(int(lock.Fd()), unix.LOCK_EX|unix.LOCK_NB); e != nil {
		return e
	}
	for _, f := range []string{template, template + ".before-guard", plugin, rulePath, conf + "/10-flannel.conflist", dir + "/helper.sha256"} {
		if e = trusted(f, true); e != nil {
			return e
		}
	}
	if _, e = os.Lstat(strings.Replace(template, "config-v3", "config", 1)); !errors.Is(e, os.ErrNotExist) {
		return errors.New("legacy containerd template conflict")
	}
	old, e := os.ReadFile(template)
	if e != nil && !errors.Is(e, os.ErrNotExist) {
		return e
	}
	_, e = os.Stat("/sys/fs/cgroup/cgroup.controllers")
	next, e := extend(old, e == nil)
	if e != nil {
		return e
	}
	raw, e := os.ReadFile(base + "agent/etc/cni/net.d/10-flannel.conflist")
	if e != nil {
		return e
	}
	cfg, e := chain(raw, p.Revision())
	if e != nil {
		return e
	}
	recorded, e := os.ReadFile(dir + "/helper.sha256")
	if e != nil && !errors.Is(e, os.ErrNotExist) {
		return e
	}
	if len(recorded) == 0 {
		for _, managed := range []string{rulePath, conf + "/10-flannel.conflist"} {
			if _, err := os.Lstat(managed); !errors.Is(err, os.ErrNotExist) {
				return fmt.Errorf("unmanaged file at %s", managed)
			}
		}
	}
	if b, e := os.ReadFile(plugin); e == nil {
		if !strings.Contains(" "+string(recorded)+" ", " "+Digest(b)+" ") {
			return errors.New("unmanaged or modified helper")
		}
	} else if !errors.Is(e, os.ErrNotExist) {
		return e
	}
	if entries, e := os.ReadDir(conf); e == nil {
		for _, entry := range entries {
			if entry.Name() != "10-flannel.conflist" && !strings.HasPrefix(entry.Name(), ".guard-") {
				return errors.New("foreign CNI configuration")
			}
		}
	} else if !errors.Is(e, os.ErrNotExist) {
		return e
	}
	if e = os.MkdirAll(conf, 0700); e != nil {
		return e
	}
	if len(old) > 0 && !bytes.Equal(old, next) {
		if _, err := os.Stat(template + ".before-guard"); errors.Is(err, os.ErrNotExist) {
			if e = atomicWrite(template+".before-guard", old, 0600); e != nil {
				return e
			}
		}
	}
	for _, f := range []struct {
		path    string
		content []byte
		mode    os.FileMode
	}{
		{dir + "/helper.sha256", []byte(string(recorded) + " " + checksum), 0600}, {plugin, bin, 0755}, {dir + "/helper.sha256", []byte(checksum), 0600}, {rulePath, p.Rules(), 0600}, {conf + "/10-flannel.conflist", cfg, 0600}, {template, next, 0600},
	} {
		if e = atomicWrite(f.path, f.content, f.mode); e != nil {
			return e
		}
	}
	fmt.Printf("guard v1 %s installed; restart K3s and verify before scheduling\n", p.Revision())
	return nil
}

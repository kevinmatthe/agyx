// agyx is a local ACP profile wrapper. It never parses credentials.
package main

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"syscall"
)

const version = "0.2.1"

const fileBackendKey = "AGY_CLI_FORCE_FILE_TOKEN_STORAGE"

var errBackendUnsupported = errors.New("agy file-token backend cannot be verified; use an official agy build with AGY_CLI_FORCE_FILE_TOKEN_STORAGE support (investigated: 1.5.27); no Keychain fallback")

// Read only the executable, never execute a capability probe or inspect auth data.
// These markers are a compatibility guard, not proof of a trusted binary's identity.
func verifyFileBackend(binary string) error {
	f, err := os.Open(binary)
	if err != nil {
		return errBackendUnsupported
	}
	defer f.Close()
	markers := []string{fileBackendKey, "forceFileFromEnv", "NewCompositeTokenStorage", "ANTIGRAVITY_GEMINI_DIR", "ANTIGRAVITY_APP_DATA_DIR"}
	found := make([]bool, len(markers))
	buffer := make([]byte, 64*1024)
	tail := ""
	for {
		n, readErr := f.Read(buffer)
		block := tail + string(buffer[:n])
		all := true
		for i, marker := range markers {
			found[i] = found[i] || strings.Contains(block, marker)
			all = all && found[i]
		}
		if all {
			return nil
		}
		if readErr != nil {
			return errBackendUnsupported
		}
		if len(block) > 128 {
			tail = block[len(block)-128:]
		} else {
			tail = block
		}
	}
}

var aliasRE = regexp.MustCompile(`^[a-z][a-z0-9_-]{0,31}$`)
var generationRE = regexp.MustCompile(`^[0-9a-f]{32}$`)
var renameFile = os.Rename // injectable filesystem failure boundary
var inspectPath = os.Lstat // injectable default-directory access guard
var errUnsafe = errors.New("unsafe ownership, permissions, links or state; refusing")

type Profile struct {
	Current       string  `json:"current"`
	Previous      *string `json:"previous"`
	Authenticated bool    `json:"authenticated"`
}
type State struct {
	Version  int                 `json:"version"`
	Active   *string             `json:"active"`
	Last     *string             `json:"last_active"`
	Profiles map[string]*Profile `json:"profiles"`
}
type Store struct {
	root  string
	state State
	lock  *os.File
}

func check(path string, dir bool) error {
	info, e := inspectPath(path)
	if e != nil {
		return e
	}
	st, ok := info.Sys().(*syscall.Stat_t)
	mode := os.FileMode(0600)
	if dir {
		mode = 0700
	}
	if !ok || int(st.Uid) != os.Getuid() || info.Mode().Perm() != mode || info.Mode()&(os.ModeSymlink|os.ModeSetuid|os.ModeSetgid|os.ModeSticky) != 0 || info.IsDir() != dir || (!dir && (!info.Mode().IsRegular() || st.Nlink != 1)) {
		return errUnsafe
	}
	return nil
}
func tree(path string) error {
	if e := check(path, true); e != nil {
		return e
	}
	entries, e := os.ReadDir(path)
	if e != nil {
		return e
	}
	for _, x := range entries {
		p := filepath.Join(path, x.Name())
		if x.IsDir() {
			e = tree(p)
		} else {
			e = check(p, false)
		}
		if e != nil {
			return e
		}
	}
	return nil
}
func mkdir(path string) error {
	e := os.Mkdir(path, 0700)
	if e != nil && !os.IsExist(e) {
		return e
	}
	return check(path, true)
}
func acquire(path string) (*os.File, error) {
	fd, e := syscall.Open(path, syscall.O_CREAT|syscall.O_RDWR|syscall.O_NOFOLLOW, 0600)
	if e != nil {
		return nil, e
	}
	f := os.NewFile(uintptr(fd), path)
	if e = check(path, false); e == nil {
		e = syscall.Flock(fd, syscall.LOCK_EX|syscall.LOCK_NB)
	}
	if e != nil {
		f.Close()
		return nil, errors.New("store or account busy or unsafe; refusing")
	}
	return f, nil
}
func syncDir(path string) error {
	f, e := os.Open(path)
	if e != nil {
		return e
	}
	defer f.Close()
	return f.Sync()
}
func syncTree(path string) error {
	if e := tree(path); e != nil {
		return e
	}
	return filepath.WalkDir(path, func(p string, d os.DirEntry, e error) error {
		if e != nil {
			return e
		}
		if d.IsDir() {
			return syncDir(p)
		}
		f, e := os.Open(p)
		if e != nil {
			return e
		}
		e = f.Sync()
		f.Close()
		return e
	})
}
func id() string {
	b := make([]byte, 16)
	if _, e := rand.Read(b); e != nil {
		panic("random source unavailable")
	}
	return hex.EncodeToString(b)
}
func atomic(path string, v any) error {
	if _, e := inspectPath(path); e == nil {
		if e = check(path, false); e != nil {
			return e
		}
	} else if !os.IsNotExist(e) {
		return e
	}
	p := filepath.Join(filepath.Dir(path), ".pending-"+id())
	f, e := os.OpenFile(p, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if e != nil {
		return e
	}
	defer os.Remove(p)
	e = json.NewEncoder(f).Encode(v)
	if e == nil {
		e = f.Sync()
	}
	ce := f.Close()
	if e == nil {
		e = ce
	}
	if e == nil {
		e = renameFile(p, path)
	}
	if e == nil {
		e = syncDir(filepath.Dir(path))
	}
	return e
}
func openStore(root string) (*Store, error) {
	home, e := os.UserHomeDir()
	if e != nil {
		return nil, e
	}
	root = filepath.Clean(root)
	forbidden := filepath.Join(home, ".gemini")
	if !filepath.IsAbs(root) || root == "/" || root == forbidden || strings.HasPrefix(root, forbidden+"/") || strings.HasPrefix(forbidden, root+"/") {
		return nil, errors.New("store must be dedicated and outside default Gemini directory")
	}
	for p := filepath.Dir(root); ; p = filepath.Dir(p) {
		i, e := inspectPath(p)
		if e != nil {
			return nil, e
		}
		if !i.IsDir() || i.Mode()&os.ModeSymlink != 0 || (i.Mode().Perm()&0022 != 0 && i.Mode()&os.ModeSticky == 0) {
			return nil, errUnsafe
		}
		if p == "/" {
			break
		}
	}
	if e = mkdir(root); e != nil {
		return nil, e
	}
	f, e := acquire(filepath.Join(root, ".lock"))
	if e != nil {
		return nil, e
	}
	s := &Store{root: root, lock: f, state: State{Version: 1, Profiles: map[string]*Profile{}}}
	fail := func(e error) (*Store, error) { f.Close(); return nil, e }
	if e = tree(root); e != nil {
		return fail(e)
	}
	b, e := os.ReadFile(filepath.Join(root, "state.json"))
	if os.IsNotExist(e) {
		return s, nil
	}
	if e != nil {
		return fail(e)
	}
	dec := json.NewDecoder(strings.NewReader(string(b)))
	dec.DisallowUnknownFields()
	if e = dec.Decode(&s.state); e != nil {
		return fail(errUnsafe)
	}
	var extra any
	if dec.Decode(&extra) != io.EOF {
		return fail(errUnsafe)
	}
	if s.state.Version != 1 || s.state.Profiles == nil {
		return fail(errUnsafe)
	}
	for n, p := range s.state.Profiles {
		if !aliasRE.MatchString(n) || p == nil || !generationRE.MatchString(p.Current) {
			return fail(errUnsafe)
		}
		for _, g := range []*string{&p.Current, p.Previous} {
			if g != nil {
				if !generationRE.MatchString(*g) {
					return fail(errUnsafe)
				}
				if e = check(filepath.Join(root, n, *g), true); e != nil {
					return fail(e)
				}
			}
		}
	}
	for _, n := range []*string{s.state.Active, s.state.Last} {
		if n != nil && s.state.Profiles[*n] == nil {
			return fail(errUnsafe)
		}
	}
	return s, nil
}
func (s *Store) save() error { return atomic(filepath.Join(s.root, "state.json"), s.state) }
func (s *Store) profile(n string) (string, *Profile, error) {
	if n == "" && s.state.Active != nil {
		n = *s.state.Active
	}
	if !aliasRE.MatchString(n) {
		return "", nil, errors.New("invalid or missing profile alias")
	}
	p := s.state.Profiles[n]
	if p == nil {
		return "", nil, errors.New("profile does not exist")
	}
	return n, p, nil
}
func fresh(parent string) (string, string, error) {
	g := id()
	base := filepath.Join(parent, g)
	if e := mkdir(base); e != nil {
		return "", "", e
	}
	for _, p := range []string{"home", "home/.gemini", "home/.gemini/antigravity-cli", "data", "data/app", "config", "cache", "runtime", "tmp", "work"} {
		if e := mkdir(filepath.Join(base, p)); e != nil {
			return "", "", e
		}
	}
	return g, base, nil
}
func (s *Store) add(n string) error {
	if !aliasRE.MatchString(n) {
		return errors.New("invalid alias")
	}
	parent := filepath.Join(s.root, n)
	if _, e := inspectPath(parent); !os.IsNotExist(e) {
		return errors.New("profile or orphan directory already exists")
	}
	if e := mkdir(parent); e != nil {
		return e
	}
	g, _, e := fresh(parent)
	if e != nil {
		return e
	}
	if e = syncTree(parent); e != nil {
		return e
	}
	s.state.Profiles[n] = &Profile{Current: g}
	return s.save()
}
func (s *Store) use(n string) error {
	n, _, e := s.profile(n)
	if e != nil {
		return e
	}
	if s.state.Active == nil || *s.state.Active != n {
		s.state.Last = s.state.Active
		s.state.Active = &n
		return s.save()
	}
	return nil
}
func (s *Store) rollback(n string) error {
	if n == "" {
		if s.state.Last == nil {
			return errors.New("no previous selection")
		}
		return s.use(*s.state.Last)
	}
	_, p, e := s.profile(n)
	if e != nil {
		return e
	}
	if p.Previous == nil {
		return errors.New("no previous successful generation")
	}
	old := p.Current
	p.Current = *p.Previous
	p.Previous = &old
	return s.save()
}
func copyTree(src, dst string) error {
	if e := tree(src); e != nil {
		return e
	}
	return filepath.WalkDir(src, func(p string, d os.DirEntry, e error) error {
		if e != nil {
			return e
		}
		rel, e := filepath.Rel(src, p)
		if e != nil {
			return e
		}
		out := filepath.Join(dst, rel)
		if d.IsDir() {
			return mkdir(out)
		}
		if e = check(p, false); e != nil {
			return e
		}
		in, e := os.Open(p)
		if e != nil {
			return e
		}
		defer in.Close()
		f, e := os.OpenFile(out, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
		if e != nil {
			return e
		}
		_, e = io.Copy(f, in)
		ce := f.Close()
		if e != nil {
			return e
		}
		return ce
	})
}
func (s *Store) run(n, binary string, login bool) (int, error) {
	n, p, e := s.profile(n)
	if e != nil {
		return 2, e
	}
	if !login && !p.Authenticated {
		return 2, errors.New("profile needs reauth")
	}
	bin, e := exec.LookPath(binary)
	if e != nil {
		return 2, errors.New("agy executable not found")
	}
	bin, e = filepath.Abs(bin)
	if e != nil {
		return 2, e
	}
	if e = verifyFileBackend(bin); e != nil {
		return 2, e
	}
	parent := filepath.Join(s.root, n)
	lock, e := acquire(filepath.Join(parent, ".lock"))
	if e != nil {
		return 2, e
	}
	defer lock.Close()
	var g, base string
	if login {
		g, base, e = fresh(parent)
	} else {
		g = id()
		base = filepath.Join(parent, g)
		e = copyTree(filepath.Join(parent, p.Current), base)
	}
	if e != nil {
		return 2, e
	}
	args := []string{"acp", "--gemini-dir", filepath.Join(base, "home/.gemini"), "--app-data-dir", filepath.Join(base, "data/app")}
	if login {
		args = append(args, "--login")
	}
	cmd := exec.Command(bin, args...)
	cmd.Dir = filepath.Join(base, "work")
	cmd.Env = []string{"HOME=" + filepath.Join(base, "home"), "PATH=" + os.Getenv("PATH"), "TMPDIR=" + filepath.Join(base, "tmp")}
	cmd.Env = append(cmd.Env, fileBackendKey+"=1",
		"ANTIGRAVITY_GEMINI_DIR="+filepath.Join(base, "home/.gemini"),
		"ANTIGRAVITY_APP_DATA_DIR="+filepath.Join(base, "data/app"))
	for k, v := range map[string]string{"XDG_DATA_HOME": "data", "XDG_STATE_HOME": "data", "XDG_CONFIG_HOME": "config", "XDG_CACHE_HOME": "cache", "XDG_RUNTIME_DIR": "runtime"} {
		cmd.Env = append(cmd.Env, k+"="+filepath.Join(base, v))
	}
	for _, k := range []string{"TERM", "LANG", "LC_ALL", "COLORTERM"} {
		if v, ok := os.LookupEnv(k); ok {
			cmd.Env = append(cmd.Env, k+"="+v)
		}
	}
	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	cmd.ExtraFiles = []*os.File{s.lock, lock}
	e = cmd.Run()
	if te := tree(base); te != nil {
		return 2, te
	}
	if e != nil {
		var exit *exec.ExitError
		if errors.As(e, &exit) {
			code := exit.ExitCode()
			if code < 1 {
				code = 1
			}
			if re := os.RemoveAll(base); re != nil {
				return 2, re
			}
			return code, nil
		}
		return 2, errors.New("official command could not start")
	}
	if e = syncTree(base); e != nil {
		return 2, e
	}
	if p.Authenticated {
		old := p.Current
		p.Previous = &old
	}
	p.Current = g
	p.Authenticated = true
	return 0, s.save()
}
func cli(args []string, out, errout io.Writer) int {
	syscall.Umask(0077)
	if len(args) > 0 && (args[0] == "version" || args[0] == "--version") {
		fmt.Fprintln(out, version)
		return 0
	}
	fs := flag.NewFlagSet("agyx", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	home, e := os.UserHomeDir()
	if e != nil {
		fmt.Fprintln(errout, "agyx: HOME unavailable")
		return 2
	}
	root := fs.String("root", filepath.Join(home, ".agyx"), "private store")
	bin := fs.String("agy", "agy", "trusted official executable")
	if len(args) == 0 || args[0] == "help" || args[0] == "--help" || args[0] == "-h" {
		fmt.Fprintln(out, "agyx [--root PATH] [--agy PATH] add|list|use|select|run|status|rollback|reauth [alias]\nagyx version | help\nACP only; run --mode tui is refused")
		return 0
	}
	if e = fs.Parse(args); e != nil {
		fmt.Fprintln(errout, "agyx: invalid arguments")
		return 2
	}
	rest := fs.Args()
	if len(rest) < 1 || len(rest) > 4 {
		fmt.Fprintln(errout, "agyx: invalid command")
		return 2
	}
	command := rest[0]
	n := ""
	if command == "run" {
		filtered := []string{}
		for i := 1; i < len(rest); i++ {
			if rest[i] == "--mode" {
				i++
				if i >= len(rest) || rest[i] != "acp" {
					fmt.Fprintln(errout, "agyx: TUI isolation unverified; ACP only")
					return 2
				}
			} else if rest[i] == "--mode=acp" {
			} else if strings.HasPrefix(rest[i], "-") {
				fmt.Fprintln(errout, "agyx: invalid mode; ACP only")
				return 2
			} else {
				filtered = append(filtered, rest[i])
			}
		}
		rest = append([]string{command}, filtered...)
	}
	if len(rest) > 2 {
		fmt.Fprintln(errout, "agyx: invalid arguments")
		return 2
	}
	if len(rest) == 2 {
		n = rest[1]
	}
	switch command {
	case "add", "use", "select":
		if !aliasRE.MatchString(n) {
			fmt.Fprintln(errout, "agyx: alias required")
			return 2
		}
	case "list", "status":
		if n != "" {
			return 2
		}
	case "run", "reauth", "rollback":
	default:
		fmt.Fprintln(errout, "agyx: unknown command")
		return 2
	}
	if runtime.GOOS != "linux" && runtime.GOOS != "darwin" {
		fmt.Fprintln(errout, "agyx: Linux or macOS required")
		return 2
	}
	s, e := openStore(*root)
	if e != nil {
		fmt.Fprintln(errout, "agyx: store unsafe, busy or unavailable; refusing")
		return 2
	}
	defer s.lock.Close()
	code := 0
	switch command {
	case "add":
		e = s.add(n)
	case "use", "select":
		e = s.use(n)
	case "rollback":
		e = s.rollback(n)
	case "run", "reauth":
		code, e = s.run(n, *bin, command == "reauth")
	case "list", "status":
		enc := json.NewEncoder(out)
		enc.SetIndent("", "  ")
		e = enc.Encode(s.state)
	}
	if e != nil {
		if errors.Is(e, errBackendUnsupported) {
			fmt.Fprintln(errout, "agyx: "+errBackendUnsupported.Error())
			return 2
		}
		fmt.Fprintln(errout, "agyx: operation failed safely; inspect private state before retrying")
		return 2
	}
	if code != 0 {
		fmt.Fprintln(errout, "agyx: official command failed; previous state retained")
	}
	return code
}
func main() { os.Exit(cli(os.Args[1:], os.Stdout, os.Stderr)) }

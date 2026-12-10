package main

import (
	"crypto/sha256"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestInstaller(t *testing.T) {
	for _, scenario := range []string{"success", "corrupt", "missing-checksum", "unexpected-archive", "symlink", "prefix"} {
		t.Run(scenario, func(t *testing.T) {
			_, base := fixture(t)
			tools := filepath.Join(base, "tools")
			assets := filepath.Join(base, "assets")
			os.Mkdir(tools, 0700)
			os.Mkdir(assets, 0700)
			stage := filepath.Join(base, "stage")
			os.Mkdir(stage, 0700)
			write(t, filepath.Join(stage, "agyx"), "#!/bin/sh\necho 0.2.1\n")
			os.Chmod(filepath.Join(stage, "agyx"), 0755)
			arch := "amd64"
			out, e := exec.Command("uname", "-m").Output()
			if e != nil {
				t.Fatal(e)
			}
			if strings.TrimSpace(string(out)) == "arm64" || strings.TrimSpace(string(out)) == "aarch64" {
				arch = "arm64"
			}
			platform := "linux"
			out, e = exec.Command("uname", "-s").Output()
			if e != nil {
				t.Fatal(e)
			}
			if strings.TrimSpace(string(out)) == "Darwin" {
				platform = "darwin"
			}
			asset := "agyx_0.2.1_" + platform + "_" + arch + ".tar.gz"
			archive := filepath.Join(assets, asset)
			if scenario == "unexpected-archive" {
				write(t, filepath.Join(stage, "extra"), "extra")
			}
			args := []string{"-czf", archive, "-C", stage, "agyx"}
			if scenario == "unexpected-archive" {
				args = append(args, "extra")
			}
			if out, e := exec.Command("tar", args...).CombinedOutput(); e != nil {
				t.Fatal(e, string(out))
			}
			data, e := os.ReadFile(archive)
			if e != nil {
				t.Fatal(e)
			}
			sum := fmt.Sprintf("%x  %s\n", sha256.Sum256(data), asset)
			if scenario == "missing-checksum" {
				sum = ""
			}
			write(t, filepath.Join(assets, "checksums.txt"), sum)
			if scenario == "corrupt" {
				write(t, archive, "corrupt")
			}
			// curl shim accepts only fixed HTTPS release paths; no network/OAuth.
			write(t, filepath.Join(tools, "curl"), `#!/bin/sh
set -eu
url=; dest=
while [ "$#" -gt 0 ]; do
 case "$1" in https://github.com/kevinmatthe/agyx/releases/download/v0.2.1/*) url=$1 ;; -o) shift; dest=$1 ;; esac
 shift
done
[ -n "$url" ] && [ -n "$dest" ]
cp "$TEST_ASSETS/${url##*/}" "$dest"
`)
			os.Chmod(filepath.Join(tools, "curl"), 0700)
			binDir := filepath.Join(base, "bin")
			os.Mkdir(binDir, 0700)
			if scenario == "symlink" {
				os.Symlink(filepath.Join(base, "outside"), filepath.Join(binDir, "agyx"))
			}
			cmd := exec.Command("sh", "install.sh")
			cmd.Env = []string{"HOME=" + os.Getenv("HOME"), "PATH=" + tools + ":" + os.Getenv("PATH"), "TEST_ASSETS=" + assets, "BIN_DIR=" + binDir}
			if scenario == "prefix" {
				binDir = filepath.Join(base, "prefix/bin")
				cmd.Env = []string{"HOME=" + os.Getenv("HOME"), "PATH=" + tools + ":" + os.Getenv("PATH"), "TEST_ASSETS=" + assets, "PREFIX=" + filepath.Join(base, "prefix")}
			}
			out, e = cmd.CombinedOutput()
			success := scenario == "success" || scenario == "prefix"
			if (e == nil) != success {
				t.Fatal(scenario, e, string(out))
			}
			if success {
				b, e := os.ReadFile(filepath.Join(binDir, "agyx"))
				if e != nil || !strings.Contains(string(b), "0.2.1") {
					t.Fatal("installation")
				}
			}
		})
	}
}

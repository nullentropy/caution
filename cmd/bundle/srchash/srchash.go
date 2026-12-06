package srchash

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"strings"
)

const File = "embedded/bundle.hash"

func Compute(root string) (goVersion, sum string, err error) {
	goVersion, err = goEnv(root, "GOVERSION")
	if err != nil {
		return "", "", err
	}
	h := sha256.New()
	fmt.Fprintf(h, "go %s\n", goVersion)

	cmd := exec.Command("go", "list", "-deps", "-json=ImportPath,Dir,Standard,GoFiles,SFiles,EmbedFiles", "./cmd/termwasm")
	cmd.Dir = root
	cmd.Env = append(os.Environ(), "GOOS=js", "GOARCH=wasm")
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return "", "", fmt.Errorf("go list: %v\n%s", err, stderr.Bytes())
	}
	dec := json.NewDecoder(bytes.NewReader(out))
	for {
		var p struct {
			ImportPath, Dir             string
			Standard                    bool
			GoFiles, SFiles, EmbedFiles []string
		}
		if err := dec.Decode(&p); err == io.EOF {
			break
		} else if err != nil {
			return "", "", err
		}
		if p.Standard {
			continue
		}
		for _, list := range [][]string{p.GoFiles, p.SFiles, p.EmbedFiles} {
			for _, name := range list {
				if err := addFile(h, path.Join(p.ImportPath, name), filepath.Join(p.Dir, name)); err != nil {
					return "", "", err
				}
			}
		}
	}

	err = filepath.WalkDir(filepath.Join(root, "web"), func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if strings.HasPrefix(d.Name(), ".") || d.IsDir() {
			return nil
		}
		rel, err := filepath.Rel(root, p)
		if err != nil {
			return err
		}
		return addFile(h, filepath.ToSlash(rel), p)
	})
	if err != nil {
		return "", "", err
	}
	return goVersion, hex.EncodeToString(h.Sum(nil)), nil
}

func Format(goVersion, sum string) string {
	return goVersion + " " + sum + "\n"
}

func addFile(h io.Writer, name, p string) error {
	b, err := os.ReadFile(p)
	if err != nil {
		return err
	}
	// git on windows may check out text files with crlf
	b = bytes.ReplaceAll(b, []byte("\r\n"), []byte("\n"))
	fmt.Fprintf(h, "%s %d\n", name, len(b))
	_, err = h.Write(b)
	return err
}

func goEnv(root, key string) (string, error) {
	cmd := exec.Command("go", "env", key)
	cmd.Dir = root
	out, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("go env %s: %v", key, err)
	}
	return strings.TrimSpace(string(out)), nil
}

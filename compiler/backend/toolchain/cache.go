package toolchain

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
)

// CacheDir returns the directory where compiled runtime objects are kept:
// $NEX_CACHE_DIR if set, otherwise "nex" in the user's cache directory.
func CacheDir() (string, error) {
	if d := os.Getenv("NEX_CACHE_DIR"); d != "" {
		return d, nil
	}
	d, err := os.UserCacheDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(d, "nex"), nil
}

// RuntimeObject returns the path of the runtime compiled to an object file
// for the given target, compiling it only when no cached copy exists. The
// cache key covers the runtime source, the clang executable and version,
// the target and debug information, so a changed runtime or compiler never
// reuses a stale object. The runtime is always optimized (-O2); it does not
// depend on the optimization level of the program.
func (c *Clang) RuntimeObject(src, triple string, debug bool) (string, error) {
	obj, _, err := c.CachedRuntimeObject(src, triple, debug)
	return obj, err
}

// CachedRuntimeObject is RuntimeObject that also reports whether the object
// was already in the cache.
func (c *Clang) CachedRuntimeObject(src, triple string, debug bool) (obj string, cached bool, err error) {
	dir, err := CacheDir()
	if err != nil {
		return "", false, err
	}
	h := sha256.New()
	fmt.Fprintf(h, "%s\x00%s\x00%s\x00%s\x00%v\x00%s/%s\x00", src, c.Path, c.Version, triple, debug, runtime.GOOS, runtime.GOARCH)
	key := hex.EncodeToString(h.Sum(nil))[:20]
	obj = filepath.Join(dir, "nexrt-"+key+".o")
	if _, err := os.Stat(obj); err == nil {
		return obj, true, nil
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", false, err
	}
	tmp, err := os.MkdirTemp(dir, "build-")
	if err != nil {
		return "", false, err
	}
	defer os.RemoveAll(tmp)
	cfile := filepath.Join(tmp, "nexrt.c")
	if err := os.WriteFile(cfile, []byte(src), 0o644); err != nil {
		return "", false, err
	}
	args := []string{"-c", "-O2"}
	if triple != "" {
		args = append(args, "--target="+triple)
	}
	if debug {
		args = append(args, "-g")
	}
	tobj := filepath.Join(tmp, "nexrt.o")
	args = append(args, cfile, "-o", tobj)
	var out bytes.Buffer
	cmd := exec.Command(c.Path, args...)
	cmd.Stdout, cmd.Stderr = &out, &out
	if err := cmd.Run(); err != nil {
		return "", false, fmt.Errorf("compiling the runtime: %v\n%s", err, out.String())
	}
	// Rename is atomic, so concurrent builds never see a partial object;
	// if another build got there first, its identical object is kept.
	if err := os.Rename(tobj, obj); err != nil {
		if _, statErr := os.Stat(obj); statErr == nil {
			return obj, false, nil
		}
		return "", false, err
	}
	return obj, false, nil
}

// versionFile is where the output of `clang --version` is cached, keyed by
// the executable's path, size and modification time, so that a build does
// not have to start clang an extra time.
func versionFile(path string, st os.FileInfo) (string, bool) {
	dir, err := CacheDir()
	if err != nil {
		return "", false
	}
	h := sha256.Sum256([]byte(fmt.Sprintf("%s\x00%d\x00%d", path, st.Size(), st.ModTime().UnixNano())))
	return filepath.Join(dir, "clang-"+hex.EncodeToString(h[:])[:20]+".version"), true
}

func cachedVersion(path string, st os.FileInfo) (string, bool) {
	f, ok := versionFile(path, st)
	if !ok {
		return "", false
	}
	b, err := os.ReadFile(f)
	if err != nil || len(b) == 0 {
		return "", false
	}
	return string(b), true
}

func storeVersion(path string, st os.FileInfo, v string) {
	f, ok := versionFile(path, st)
	if !ok || v == "" {
		return
	}
	if err := os.MkdirAll(filepath.Dir(f), 0o755); err != nil {
		return
	}
	tmp := f + ".tmp" + fmt.Sprint(os.Getpid())
	if os.WriteFile(tmp, []byte(v), 0o644) == nil {
		_ = os.Rename(tmp, f)
	}
}

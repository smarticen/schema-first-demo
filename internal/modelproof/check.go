package modelproof

import (
	"context"
	"crypto/sha256"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"slices"
	"strings"
	"sync"

	"schema-first-demo/formal"
)

// Bind saved proofs to the exact embedded Lean sources, toolchain selection
// and the single and paired proof templates. The digest is an index for reproducibility, not a
// signature; --check rederives the terms and still invokes the kernel.
var checkerDigest = sync.OnceValue(func() string {
	h := sha256.New()
	_, _ = fmt.Fprintf(h, "%x\n", sha256.Sum256(optionReference()))
	for _, tmpl := range []string{source, requirements, pairedSource, pairedRequirements, auditSource} {
		_, _ = fmt.Fprintf(h, "%x\n", sha256.Sum256([]byte(tmpl)))
	}
	err := fs.WalkDir(formal.FS, "lean", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		data, err := formal.FS.ReadFile(path)
		if err != nil {
			return err
		}
		_, _ = fmt.Fprintf(h, "%q %x\n", path, sha256.Sum256(data))
		return nil
	})
	if err != nil {
		// A missing embedded project is a broken framework build.
		panic(err)
	}
	return fmt.Sprintf("%x", h.Sum(nil))
})

// Check runs only the embedded, pinned Lake project in a clean directory.
// Neither a caller's lakefile nor any existing proof file is executed.
func (p *Proof) Check(ctx context.Context) (string, error) {
	return p.CheckWithEvidence(ctx, "")
}

// CheckWithEvidence exports the exact sources, obligations, input and
// reports used by this successful check. Never export the compiled cache.
func (p *Proof) CheckWithEvidence(ctx context.Context, out string) (string, error) {
	if _, err := exec.LookPath("lake"); err != nil {
		return "", fmt.Errorf("sf prove requires Lean 4 with Lake and elan: %w", err)
	}
	root, err := os.MkdirTemp("", "sf-proof-*")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(root)
	project, err := fs.Sub(formal.FS, "lean")
	if err != nil {
		return "", err
	}
	files, marker, err := p.auditFiles()
	if err != nil {
		return "", err
	}
	if err := writeProject(root, project, files); err != nil {
		return "", err
	}
	run := func(args ...string) (string, error) {
		cmd := exec.CommandContext(ctx, "lake", args...)
		cmd.Dir = root
		// Avoid resolving an ambient Application.olean or overriding the
		// embedded toolchain with a project-specific elan selection.
		cmd.Env = slices.DeleteFunc(cmd.Environ(), func(kv string) bool {
			key, _, _ := strings.Cut(kv, "=")
			switch strings.ToUpper(key) {
			case "LEAN_PATH", "LEAN_SRC_PATH", "LEAN_SYSROOT", "LEAN_OPTS", "ELAN_TOOLCHAIN":
				return true
			}
			return false
		})
		raw, err := cmd.CombinedOutput()
		if err != nil {
			return "", fmt.Errorf("lake %s: %w\n%s", strings.Join(args, " "), err, raw)
		}
		if args[0] == "env" && !strings.Contains(string(raw), "SfCore checked ") {
			return "", fmt.Errorf("missing axiom audit for %s", args[len(args)-1])
		}
		return strings.TrimSpace(string(raw)), nil
	}
	if _, err = run("build"); err != nil {
		return "", err
	}
	report, err := run("env", "lean", "-o", ".lake/build/lib/lean/Application.olean", "Application.lean")
	if err != nil {
		return "", err
	}
	if auditReport, err := run("env", "lean", "--run", "Obligations.lean"); err != nil {
		return "", err
	} else if !slices.Contains(strings.Split(auditReport, "\n"), marker) {
		return "", fmt.Errorf("original input and observation audit did not run")
	}
	if out != "" {
		if err := exportEvidence(out, project, files, marker); err != nil {
			return "", fmt.Errorf("export proof evidence: %w", err)
		}
	}
	return report + "\n" + marker, nil
}

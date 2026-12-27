package cli

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	v2 "schema-first-demo/gen/go/sf/arch/v2"
	"schema-first-demo/internal/modelproof"

	"github.com/spf13/cobra"
	"google.golang.org/protobuf/types/descriptorpb"
)

type proveOptions struct {
	dir, input, out, target, generated, peer, check, evidence, checkEvidence string
	files                                                                    []string
	requirePipeline, requireBindings                                         bool
}

func newProveCmd() *cobra.Command {
	var opts proveOptions
	cmd := &cobra.Command{
		Use:   "prove",
		Args:  cobra.NoArgs,
		Short: "Check the Protobuf model and optional generated Go and TypeScript contracts in Lean 4",
		Long:  "Check the source graph, method contracts and typed pipelines in Lean 4. With --generated, inspect an already built, trusted application without regenerating it. Use --peer to compare a second built application with the other backend language against the very same model. This runs project initialization code and local toolchains. It does not prove custom kernels or compiled binaries.",
		RunE: func(cmd *cobra.Command, _ []string) error {
			return opts.prove(cmd.Context())
		},
	}
	cmd.Flags().StringVarP(&opts.dir, "dir", "d", ".", "project or schema-only directory")
	cmd.Flags().StringVar(&opts.input, "descriptor-set", "", "compiled FileDescriptorSet including imports")
	cmd.Flags().StringVar(&opts.target, "target", "", "schema-only or descriptor-set target (go, fullstack or typescript)")
	cmd.Flags().StringArrayVar(&opts.files, "file-to-generate", nil, "application input path in the descriptor set (repeatable, default all files)")
	cmd.Flags().StringVar(&opts.generated, "generated", "", "also check an existing trusted application directory (runs Go/Node probes)")
	cmd.Flags().StringVar(&opts.peer, "peer", "", "with --generated, prove agreement with a trusted application using the other backend")
	cmd.Flags().StringVar(&opts.check, "check", "", "require an existing .lean module to equal the verified terms and provenance")
	cmd.Flags().StringVar(&opts.checkEvidence, "check-evidence", "", "compare a saved bundle with fresh inputs, reports and proof sources without running its code")
	cmd.Flags().StringVar(&opts.evidence, "evidence-out", "", "save the verified Lean project, binary input and raw observations to a new directory")
	cmd.Flags().StringVarP(&opts.out, "out", "o", "", "save the verified module to a .lean file")
	cmd.Flags().BoolVar(&opts.requireBindings, "require-bindings", false, "require an RPC or typed worker binding for every hosted API cell and no unresolved pipeline channels")
	cmd.Flags().BoolVar(&opts.requirePipeline, "require-pipeline", false, "require an executable local pipeline and no unresolved local routes")
	cmd.MarkFlagsMutuallyExclusive("dir", "descriptor-set")
	cmd.MarkFlagsMutuallyExclusive("out", "check")
	return cmd
}

// A plain FileDescriptorSet has neither a project target nor a plugin's
// FileToGenerate. Allow callers to supply both, retaining all imports for
// resolution. Never silently ignore a misspelled input or a project setting.
func (o proveOptions) projection() (*modelproof.Proof, v2.TargetLanguage, error) {
	if o.input == "" && len(o.files) != 0 {
		return nil, 0, fmt.Errorf("--file-to-generate requires --descriptor-set, projects use the API module")
	}
	if err := validateTarget(o.target); err != nil {
		return nil, 0, err
	}
	snapshot, lang, err := proofSnapshot(o.dir, o.input, o.target)
	if err != nil {
		return nil, 0, err
	}
	entries, err := o.proofInputs(snapshot.set)
	if err != nil {
		return nil, 0, err
	}
	var include func(string) bool
	if o.input == "" {
		include = apiInputs(o.dir)
	} else {
		lang = (&ProjectConfig{Target: o.target}).language()
		if len(o.files) > 0 {
			selected := make(map[string]bool, len(entries))
			for _, name := range entries {
				selected[name] = true
			}
			include = func(name string) bool { return selected[name] }
		}
	}
	proof, err := modelproof.GenerateForSnapshot(snapshot.set, snapshot.bytes, lang, include)
	if err != nil {
		return nil, 0, err
	}
	if err := proof.SetInputs(entries); err != nil {
		return nil, 0, err
	}
	return proof, lang, nil
}

func (o proveOptions) prove(ctx context.Context) error {
	if o.peer != "" && o.generated == "" {
		return fmt.Errorf("--peer requires --generated")
	}
	proof, lang, err := o.projection()
	if err != nil {
		return err
	}
	if err = o.checkBindings(proof, "model"); err != nil {
		return err
	}
	for _, w := range proof.Warnings {
		fmt.Fprintln(os.Stderr, w)
	}
	if o.requirePipeline && (len(proof.Pipelines) == 0 || len(proof.Warnings) != 0) {
		return fmt.Errorf("expected a complete local pipeline for %s", lang)
	}
	var observation string
	if o.generated != "" {
		if proof, observation, err = o.observe(ctx, proof); err != nil {
			return err
		}
	}
	if o.check != "" {
		// Compile only our freshly derived module. Never run Lean source
		// supplied by an application even if it contains the right header.
		existing, err := os.ReadFile(o.check)
		if err != nil {
			return err
		}
		if !bytes.Equal(existing, proof.Source) {
			return fmt.Errorf("%s does not match the current application proof and provenance", o.check)
		}
	}
	if o.checkEvidence != "" {
		if err := proof.MatchEvidence(o.checkEvidence); err != nil {
			return fmt.Errorf("--check-evidence: %w", err)
		}
	}
	result, err := proof.CheckWithEvidence(ctx, o.evidence)
	if err != nil {
		return err
	}
	if o.out != "" {
		if err = saveProof(o.out, proof.Source); err != nil {
			return err
		}
	}
	fmt.Println(result)
	if o.checkEvidence != "" {
		fmt.Println("Saved evidence matches fresh inputs, reports and proof sources.")
	}
	if observation != "" {
		fmt.Println(observation)
	}
	fmt.Printf("Lean verified the model projection (cells=%d, internal=%d, synchronous=%d, bounded=%d, boundary channels=%d).\n", proof.Cells, proof.Internal, proof.Synchronous, proof.Bounded, proof.External)
	fmt.Printf("Checked %d local pipeline(s).\n", len(proof.Pipelines))
	for _, p := range proof.Pipelines {
		fmt.Printf("  %s (%d stages, queued + running slots <= %d)\n", p.Name, len(p.Stages), p.Budget)
	}
	return nil
}

func (o proveOptions) checkBindings(p *modelproof.Proof, label string) error {
	if len(p.Unbound) > 0 {
		const limit = 8
		list := strings.Join(p.Unbound[:min(limit, len(p.Unbound))], ", ")
		if len(p.Unbound) > limit {
			list += fmt.Sprintf(" and %d others", len(p.Unbound)-limit)
		}
		detail := fmt.Sprintf("%s has %d hosted cell(s) without a generated RPC or typed worker binding: %s", label, len(p.Unbound), list)
		if o.requireBindings {
			return fmt.Errorf("%s", detail)
		}
		fmt.Fprintln(os.Stderr, "[WARN]", detail)
	}
	if o.requireBindings && (len(p.Warnings) != 0 || len(p.Contract.Uncovered) > 0) {
		return fmt.Errorf("%s has unresolved local pipeline bindings: %v", label, p.Contract.Uncovered)
	}
	return nil
}

// A schema-only proof has no dependency on migrations, an application
// skeleton, node_modules or the Go toolchain. Keep model directories read-only.
func proofDescriptors(dir, input, target string) (*descriptorpb.FileDescriptorSet, v2.TargetLanguage, error) {
	snap, lang, err := proofSnapshot(dir, input, target)
	return snap.set, lang, err
}

func proofSnapshot(dir, input, target string) (descriptorSnapshot, v2.TargetLanguage, error) {
	lang := v2.TargetLanguage_TARGET_LANGUAGE_GO
	if input != "" {
		snap, err := readSnapshot(input)
		return snap, lang, err
	}
	root, err := filepath.Abs(dir)
	if err != nil {
		return descriptorSnapshot{}, lang, err
	}
	cfg, err := loadConfigForTarget(root, target)
	if err != nil {
		return descriptorSnapshot{}, lang, err
	}
	lang = cfg.language()
	temp, err := os.MkdirTemp("", "sf-proto-*")
	if err != nil {
		return descriptorSnapshot{}, lang, err
	}
	defer os.RemoveAll(temp)
	if isSchemaOnlyDir(root) {
		if err = syncModelInputs(root, temp); err != nil {
			return descriptorSnapshot{}, lang, err
		}
		// Same import roots and pinned dependencies as the application, with
		// no configuration module (it contains no application services).
		module := cfg.GoModule
		if cfg.Target == targetTypeScript {
			module = "generated.local"
		}
		if err = prepareAPIWorkspace(temp, module); err != nil {
			return descriptorSnapshot{}, lang, err
		}
		root = temp
	}
	fds, err := compileSnapshot(root, buildToolEnv(), filepath.Join(temp, "proof.binpb"))
	return fds, lang, err
}

// Never replace a hand-written theorem or leave a partially written proof.
func saveProof(out string, src []byte) error {
	if !strings.HasSuffix(out, ".lean") {
		return fmt.Errorf("proof output must end in .lean")
	}
	if data, err := os.ReadFile(out); err == nil {
		if !bytes.HasPrefix(data, []byte(modelproof.Header+"\n")) {
			return fmt.Errorf("refusing to replace existing source %s", out)
		}
	} else if !os.IsNotExist(err) {
		return err
	}
	dir := filepath.Dir(out)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".sf-proof-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	_, err = tmp.Write(src)
	if closeErr := tmp.Close(); err != nil {
		return err
	} else if closeErr != nil {
		return closeErr
	}
	return os.Rename(tmp.Name(), out)
}

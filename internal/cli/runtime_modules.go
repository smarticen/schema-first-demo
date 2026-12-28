package cli

import "schema-first-demo/internal/plugin/sfgo"

func seedRuntimeModules(dir string, env []string) error {
	args, err := sfgo.RuntimeModuleArgs(dir)
	if err != nil || len(args) == 0 {
		return err
	}
	return runCmd(dir, env, "go", args...)
}

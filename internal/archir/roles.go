package archir

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"unicode"

	"schema-first-demo/internal/sfopts"

	"google.golang.org/protobuf/reflect/protoreflect"
)

// RoleSet retains the original edges for Casbin and the normalized grants
// for targets which consume flat rules. File is the owning Protobuf input.
type RoleSet struct {
	File  string
	Roles []Role
}

type Role struct {
	Name                                 string
	Permissions, Inherits                []string
	EffectivePermissions, EffectiveRoles []string
}

// CollectRoles only accepts the application's FileToGenerate descriptors.
// Importing a dependency must not implicitly grant any of its permissions.
func CollectRoles(inputs []protoreflect.FileDescriptor) (RoleSet, error) {
	var result RoleSet
	index := make(map[string]*Role)
	for _, file := range inputs {
		opts, _ := sfopts.GetFileArchOptions(file)
		if len(opts.GetRoles()) == 0 {
			continue
		}
		if result.File != "" {
			return RoleSet{}, fmt.Errorf("declare file_arch.roles once per application, found in %s and %s", result.File, file.Path())
		}
		result.File = file.Path()
		for _, r := range opts.GetRoles() {
			name := r.GetName()
			// Casbin indexes a policy tuple by its comma-separated fields.
			if !validGrantName(name) || strings.Contains(name, ",") || index[name] != nil {
				return RoleSet{}, fmt.Errorf("%s: invalid or duplicate role %q", result.File, name)
			}
			perms, err := grantNames(r.GetPermissions(), "permission")
			if err != nil {
				return RoleSet{}, fmt.Errorf("%s: role %q: %w", result.File, name, err)
			}
			parents, err := grantNames(r.GetInherits(), "parent")
			if err != nil {
				return RoleSet{}, fmt.Errorf("%s: role %q: %w", result.File, name, err)
			}
			index[name] = &Role{Name: name, Permissions: perms, Inherits: parents}
		}
	}
	if result.File == "" {
		return result, nil // Existing external identity providers own their role vocabulary.
	}

	visiting := make(map[string]bool)
	var resolve func(*Role) error
	resolve = func(role *Role) error {
		if role.EffectiveRoles != nil {
			return nil
		}
		if visiting[role.Name] {
			return fmt.Errorf("role inheritance cycle at %q", role.Name)
		}
		visiting[role.Name] = true
		roles := map[string]bool{role.Name: true}
		permissions := make(map[string]bool)
		for _, p := range role.Permissions {
			permissions[p] = true
		}
		for _, name := range role.Inherits {
			parent := index[name]
			if parent == nil {
				return fmt.Errorf("role %q inherits unknown role %q", role.Name, name)
			}
			if err := resolve(parent); err != nil {
				return err
			}
			for _, inherited := range parent.EffectiveRoles {
				roles[inherited] = true
			}
			for _, p := range parent.EffectivePermissions {
				permissions[p] = true
			}
		}
		delete(visiting, role.Name)
		role.EffectivePermissions = slices.Sorted(maps.Keys(permissions))
		role.EffectiveRoles = slices.Sorted(maps.Keys(roles))
		return nil
	}
	for _, name := range slices.Sorted(maps.Keys(index)) {
		role := index[name]
		if err := resolve(role); err != nil {
			return RoleSet{}, fmt.Errorf("%s: %w", result.File, err)
		}
		result.Roles = append(result.Roles, *role)
	}
	for _, file := range inputs {
		for i := range file.Services().Len() {
			methods := file.Services().Get(i).Methods()
			for j := range methods.Len() {
				method := methods.Get(j)
				port, _ := sfopts.GetPortOptions(method)
				for _, name := range port.GetPolicy().GetAuth().GetRoles() {
					if index[name] == nil {
						return RoleSet{}, fmt.Errorf("%s: unknown role %q in auth.roles", method.FullName(), name)
					}
				}
			}
		}
	}
	return result, nil
}

func validGrantName(name string) bool {
	return name != "" && strings.TrimSpace(name) == name && strings.IndexFunc(name, unicode.IsControl) < 0
}

func grantNames(names []string, kind string) ([]string, error) {
	out := slices.Clone(names)
	slices.Sort(out)
	for i, name := range out {
		if !validGrantName(name) || (i > 0 && out[i-1] == name) {
			return nil, fmt.Errorf("invalid or duplicate %s %q", kind, name)
		}
	}
	return out, nil
}

package codegen

import (
	"fmt"
	"slices"
)

type transactionEffects struct {
	Packages []RequestPackageModel
	Methods  []transactionMethod
}

type transactionMethod struct {
	Name, Input, Output, RPC string
}

// TransactionRPCs reports the exact protobuf methods selected for the wrappers.
func (b *Bindings) TransactionRPCs() map[string]bool {
	if b == nil || len(b.transactions.Methods) == 0 {
		return nil
	}
	selected := make(map[string]bool, len(b.transactions.Methods))
	for _, m := range b.transactions.Methods {
		selected[m.RPC] = true
	}
	return selected
}

// The application port wraps matching RPCs. Other transaction policies
// still require a transaction provider in the usecase.
func (model *ProjectModel) bindTransactions(b *Bindings) error {
	label := b.TransactionEffect
	if label == "" {
		return nil
	}
	if model.DB == "none" {
		return fmt.Errorf("transaction_effect %q requires a database", label)
	}
	selected := &b.transactions
	public := map[string]bool{}
	for _, name := range []string{b.Principal, b.Middleware, b.ResponseGuard, b.DownloadAuth, b.DownloadGuard} {
		public[name] = true
	}
	for name := range b.HTTPHandlers {
		public[name] = true
	}
	for _, op := range model.Operations {
		public[op.DeliveryGuard] = true
	}
	for _, svc := range model.Services {
		pkg := ""
		for _, m := range svc.Methods {
			customRPC := !svc.Internal && (!svc.IsCRUD || m.CRUDRole == "")
			if customRPC {
				public[m.GoName] = true
			}
			if m.Transaction != label {
				continue
			}
			if !customRPC || m.ClientStream || m.ServerStream {
				return fmt.Errorf("%s.%s: transaction_effect %q requires a public non-CRUD unary RPC", svc.FullName, m.GoName, label)
			}
			if pkg == "" {
				pkg = fmt.Sprintf("contract%d", len(selected.Packages))
				selected.Packages = append(selected.Packages, RequestPackageModel{pkg, string(model.contractPackage(svc))})
			}
			selected.Methods = append(selected.Methods, transactionMethod{
				Name: m.GoName, RPC: svc.FullName + "." + m.ProtoName,
				Input: pkg + "." + m.Input.GoIdent.GoName, Output: pkg + "." + m.Output.GoIdent.GoName,
			})
		}
	}
	if len(selected.Methods) == 0 {
		return fmt.Errorf("transaction_effect %q matches no RPC policy.transaction", label)
	}
	if b.Application == "TransactionEffects" || b.Application == "BindTransactionEffects" || public["TransactionEffects"] {
		return fmt.Errorf("transaction_effect %q conflicts with application bindings", label)
	}
	for _, m := range selected.Methods {
		if public["Apply"+m.Name] {
			return fmt.Errorf("transaction_effect %q: Apply%s conflicts with an application method", label, m.Name)
		}
	}
	model.transactionProviders(label)
	return nil
}

func (model *ProjectModel) transactionProviders(selected string) {
	for _, svc := range model.Services {
		svc.NeedsTx = slices.ContainsFunc(svc.Methods, func(m *MethodModel) bool {
			return m.Transaction != "" && m.Transaction != selected
		})
	}
}

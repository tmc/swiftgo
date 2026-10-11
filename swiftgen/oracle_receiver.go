package swiftgen

import (
	"fmt"
	"sort"
	"strings"
)

func (g *Generator) validateSwiftReceiverFactories(receivers []ReceiverBinding) error {
	names := make([]string, 0, len(g.SwiftReceiverFactories))
	for name := range g.SwiftReceiverFactories {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		if strings.TrimSpace(g.SwiftReceiverFactories[name]) == "" {
			return fmt.Errorf("generate %s: empty Swift receiver factory for %s", g.Module, name)
		}
		found := false
		for _, receiver := range receivers {
			if receiver.TypeName != name {
				continue
			}
			found = true
			if len(receiver.InitParams) != 0 || receiver.InitThrows {
				return fmt.Errorf("generate %s: Swift receiver factory for %s requires a non-throwing zero-argument initializer", g.Module, name)
			}
		}
		if !found {
			return fmt.Errorf("generate %s: Swift receiver factory names unbound receiver %s", g.Module, name)
		}
	}
	return nil
}

func (g *Generator) receiverSwiftExpr(receiver ReceiverBinding, args string) string {
	if receiver.init != nil && receiver.init.fileSystemRepresentation {
		// The generated sample passes filesystem text as the first argument.
		// Keep the pointer within withCString for the entire initializer call.
		path, rest, ok := strings.Cut(strings.TrimPrefix(args, "fileURLWithFileSystemRepresentation: "), ", isDirectory: ")
		if ok {
			return path + ".withCString { " + receiver.TypeName + "(fileURLWithFileSystemRepresentation: $0, isDirectory: " + rest + ") }"
		}
	}
	if expression := g.SwiftReceiverFactories[receiver.TypeName]; expression != "" {
		return "(" + expression + ")"
	}
	return receiver.TypeName + "(" + args + ")"
}

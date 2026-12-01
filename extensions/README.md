# Industry extensions

This directory is reserved for optional, factory-industry packages. Keep material and drawing attributes, process routing, inspection policies, print fields, and device adapters here as they acquire implementations.

The core modules own document identity, quantities, workflow, and settlement rules. Add industry data in separate tables keyed to the corresponding core record. Connect industry code through explicit service and print-data contracts.

The v1 [inspection example](../src/api/internal/extensions/example_inspection/) demonstrates the public document contracts. Run `go test ./src/api/internal/extensions/example_inspection/...` from the repository root.

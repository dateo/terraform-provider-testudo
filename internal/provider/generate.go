// Copyright (c) dateo
// SPDX-License-Identifier: Apache-2.0

package provider

// Generate the resources and data sources, then the documentation. Both run
// here, in this order, so that `go generate ./...` documents what it just
// generated.
//go:generate go run ../gen/cmd/tfgen -schema ../../api/openapi.json -kinds ../../kinds.yaml -out . -examples ../../examples
//go:generate go tool tfplugindocs generate --provider-name testudo --provider-dir ../..

// Copyright (c) dateo
// SPDX-License-Identifier: Apache-2.0

// Command tfgen generates the provider's resources and data sources from
// api/openapi.json for the kinds in kinds.yaml. It runs from go generate
// in internal/provider.
package main

import (
	"flag"
	"fmt"
	"os"

	"github.com/dateo/terraform-provider-testudo/internal/gen"
)

func main() {
	var opts gen.Options
	flag.StringVar(&opts.Schema, "schema", "api/openapi.json", "Testudo's OpenAPI document")
	flag.StringVar(&opts.Kinds, "kinds", "kinds.yaml", "the kinds to generate")
	flag.StringVar(&opts.Out, "out", "internal/provider", "directory for zz_generated_*.go")
	flag.StringVar(&opts.Examples, "examples", "examples", "directory for example stubs; empty skips them")
	flag.Parse()
	if err := gen.Run(opts); err != nil {
		fmt.Fprintln(os.Stderr, "tfgen:", err)
		os.Exit(1)
	}
}

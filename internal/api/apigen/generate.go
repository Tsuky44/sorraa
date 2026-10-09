// Package apigen is the server interface and the types generated from
// api/openapi.yaml (ADR 0007). Edit the contract, then run the generator.
package apigen

//go:generate go tool -modfile=../../../tools/tools.mod oapi-codegen -config config.yaml ../../../api/openapi.yaml

// Copyright 2025 Google Inc. All rights reserved.
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package main

import (
	"fmt"
	"go/ast"
	"strings"
)

func (g *gobGen) generateEncodeForStruct(encodeBody *strings.Builder, pkgName string, t *ast.StructType, fieldName string) {
	for _, f := range t.Fields.List {
		encodeBody.WriteString("\n")
		fName := fieldName + "."
		if len(f.Names) == 0 {
			typeRef := g.findTypeReference(f.Type, pkgName)
			g.generateEncodeForType(encodeBody, pkgName, f.Type, fName+typeRef.typeName)
		} else {
			for _, name := range f.Names {
				g.generateEncodeForType(encodeBody, pkgName, f.Type, fName+name.Name)
			}
		}
	}
}

func (g *gobGen) generateDecodeForStruct(decodeBody *strings.Builder, pkgName string, t *ast.StructType, fieldName string) {
	for _, f := range t.Fields.List {
		decodeBody.WriteString("\n")
		fName := fieldName + "."
		if len(f.Names) == 0 {
			typeRef := g.findTypeReference(f.Type, pkgName)
			g.generateDecodeForType(decodeBody, pkgName, f.Type, fName+typeRef.typeName)
		} else {
			for _, name := range f.Names {
				g.generateDecodeForType(decodeBody, pkgName, f.Type, fName+name.Name)
			}
		}
	}
}

func (g *gobGen) generateHashForStruct(hashBody *strings.Builder, pkgName, structName string, t *ast.StructType, fieldName string) {
	if structName == "" {
		// anonymous struct
		structName = fieldName
	}
	typeNameForHash := g.getTypeNameForHash(pkgName, structName)
	hashBody.WriteString(fmt.Sprintf("\thasher.WriteString(%s)\n", typeNameForHash))
	numFields := 0
	for _, f := range t.Fields.List {
		if len(f.Names) > 0 {
			numFields += len(f.Names)
		} else {
			numFields++ // Count embedded field
		}
	}
	hashBody.WriteString(fmt.Sprintf("\thasher.WriteInt(%d)\n", numFields))

	for _, f := range t.Fields.List {
		fName := fieldName + "."
		if len(f.Names) == 0 {
			typeRef := g.findTypeReference(f.Type, pkgName)
			g.generateHashForType(hashBody, pkgName, f.Type, fName+typeRef.typeName)
		} else {
			for _, name := range f.Names {
				g.generateHashForType(hashBody, pkgName, f.Type, fName+name.Name)
			}
		}
	}
}

func (g *gobGen) getFieldNames(f *ast.Field, pkgName string) []string {
	if len(f.Names) == 0 {
		typeRef := g.findTypeReference(f.Type, pkgName)
		return []string{typeRef.typeName}
	}
	names := make([]string, len(f.Names))
	for i, name := range f.Names {
		names[i] = name.Name
	}
	return names
}

func (g *gobGen) generateCopyFromForStruct(copyBody *strings.Builder, pkgName, structName string, t *ast.StructType) error {
	copyBody.WriteString(fmt.Sprintf("func (c *%s) CopyFrom(src interface{}) bool {\n", structName))
	copyBody.WriteString(fmt.Sprintf("\ts, ok := src.(*%s)\n", structName))
	copyBody.WriteString("\tif !ok {\n\t\treturn false\n\t}\n")
	copyBody.WriteString("\t*c = *s\n")

	hasSlices := false
	var processFields func(fields []*ast.Field, prefix string) error
	processFields = func(fields []*ast.Field, prefix string) error {
		for _, f := range fields {
			fNames := g.getFieldNames(f, pkgName)
			for _, name := range fNames {
				if !ast.IsExported(name) {
					return fmt.Errorf("cannot generate CopyFrom for %s.%s%s: unexported private fields are not allowed in property structs", structName, prefix, name)
				}
			}

			switch fType := f.Type.(type) {
			case *ast.Ident, *ast.SelectorExpr, *ast.IndexExpr:
				typeRef := g.findTypeReference(f.Type, pkgName)
				if typeRef.typeName == "Configurable" {
					for _, name := range fNames {
						copyBody.WriteString(fmt.Sprintf("\tc.%s%s = s.%s%s.Clone()\n", prefix, name, prefix, name))
					}
				} else {
					tDef := g.findType(typeRef)
					if tDef == Interface || typeRef.typeName == "any" {
						return fmt.Errorf("cannot generate CopyFrom for %s: interface field type %s is unsupported", structName, typeRef.fullName())
					}
					if tDef == Slice {
						for _, name := range fNames {
							copyBody.WriteString(fmt.Sprintf("\tc.%s%s = slices.Clone(s.%s%s)\n", prefix, name, prefix, name))
							hasSlices = true
						}
					} else if tDef == Struct {
						ts := g.pkgStructs[typeRef.pkgName][typeRef.typeName]
						if ts == nil {
							continue
						}
						innerStruct, ok := ts.Type.(*ast.StructType)
						if !ok {
							continue
						}
						if typeRef.pkgName != g.curPackage && typeRef.pkgName != "" {
							if g.structHasComplexFields(innerStruct, typeRef.pkgName) {
								return fmt.Errorf("cannot generate CopyFrom for %s: imported struct field %s contains pointer or slice fields", structName, typeRef.fullName())
							}
						} else {
							for _, name := range fNames {
								if err := processFields(innerStruct.Fields.List, prefix+name+"."); err != nil {
									return err
								}
							}
						}
					}
				}

			case *ast.StructType:
				for _, name := range fNames {
					if err := processFields(fType.Fields.List, prefix+name+"."); err != nil {
						return err
					}
				}

			case *ast.ArrayType:
				if fType.Len != nil {
					return fmt.Errorf("cannot generate CopyFrom for %s: fixed-length array is unsupported", structName)
				}
				if _, isStar := fType.Elt.(*ast.StarExpr); isStar {
					return fmt.Errorf("cannot generate CopyFrom for %s: slice of pointers element type is unsupported", structName)
				}
				if _, isMap := fType.Elt.(*ast.MapType); isMap {
					return fmt.Errorf("cannot generate CopyFrom for %s: slice of maps element type is unsupported", structName)
				}
				if _, isInterface := fType.Elt.(*ast.InterfaceType); isInterface {
					return fmt.Errorf("cannot generate CopyFrom for %s: slice of interfaces element type is unsupported", structName)
				}
				eltRef := g.findTypeReference(fType.Elt, pkgName)
				eltDef := g.findType(eltRef)
				if eltDef == Interface || eltRef.typeName == "any" {
					return fmt.Errorf("cannot generate CopyFrom for %s: slice of interfaces element type is unsupported", structName)
				}
				// Note: We don't check for struct slices, as the behavior with the reflective CopyProperties is to simply
				// shallow copy the slice struct elements, and we mimic that behavior here.
				for _, name := range fNames {
					copyBody.WriteString(fmt.Sprintf("\tc.%s%s = slices.Clone(s.%s%s)\n", prefix, name, prefix, name))
					hasSlices = true
				}

			case *ast.StarExpr: // Pointer *T
				switch elt := fType.X.(type) {
				case *ast.Ident, *ast.SelectorExpr:
					eltRef := g.findTypeReference(elt, pkgName)
					eltDef := g.findType(eltRef)
					if eltDef == Struct {
						return fmt.Errorf("cannot generate CopyFrom for %s: pointer to struct type %s is unsupported", structName, eltRef.fullName())
					}
					for _, name := range fNames {
						copyBody.WriteString(fmt.Sprintf("\tif s.%s%s != nil {\n\t\tval := *s.%s%s\n\t\tc.%s%s = &val\n\t}\n", prefix, name, prefix, name, prefix, name))
					}
				default:
					return fmt.Errorf("cannot generate CopyFrom for %s: pointer to complex type %T is unsupported", structName, elt)
				}

			case *ast.MapType:
				return fmt.Errorf("cannot generate CopyFrom for %s: map field type is unsupported", structName)

			case *ast.ChanType, *ast.FuncType:
				return fmt.Errorf("cannot generate CopyFrom for %s: channel or function field type is unsupported", structName)

			case *ast.InterfaceType:
				return fmt.Errorf("cannot generate CopyFrom for %s: interface field type is unsupported", structName)
			}
		}
		return nil
	}

	if err := processFields(t.Fields.List, ""); err != nil {
		return err
	}
	if hasSlices {
		g.imports[`"slices"`] = true
	}
	copyBody.WriteString("\treturn true\n}\n")
	return nil
}

func (g *gobGen) structHasComplexFields(st *ast.StructType, pkgName string) bool {
	for _, f := range st.Fields.List {
		switch fType := f.Type.(type) {
		case *ast.StarExpr, *ast.ArrayType, *ast.MapType, *ast.InterfaceType:
			return true
		case *ast.StructType:
			if g.structHasComplexFields(fType, pkgName) {
				return true
			}
		case *ast.Ident, *ast.SelectorExpr, *ast.IndexExpr:
			typeRef := g.findTypeReference(f.Type, pkgName)
			if typeRef.typeName == "Configurable" {
				return true
			}
			tDef := g.findType(typeRef)
			if tDef == Slice || tDef == Pointer || tDef == Map || tDef == Interface || tDef == Array {
				return true
			}
			if tDef == Struct {
				ts := g.pkgStructs[typeRef.pkgName][typeRef.typeName]
				if ts != nil {
					if innerStruct, ok := ts.Type.(*ast.StructType); ok {
						if g.structHasComplexFields(innerStruct, typeRef.pkgName) {
							return true
						}
					}
				}
			}
		}
	}
	return false
}

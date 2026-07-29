// Copyright 2014 Google Inc. All rights reserved.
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

package bootstrap

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/google/blueprint"
	"github.com/google/blueprint/depset"
	"github.com/google/blueprint/pathtools"
	"github.com/google/blueprint/prebuiltos"
	"github.com/google/blueprint/proptools"
)

//go:generate go run ../../blueprint/gobtools/codegen

var (
	pctx = blueprint.NewPackageContext("github.com/google/blueprint/bootstrap")

	goTestMainCmd   = pctx.StaticVariable("goTestMainCmd", filepath.Join("$ToolDir", "gotestmain"))
	goTestRunnerCmd = pctx.StaticVariable("goTestRunnerCmd", filepath.Join("$ToolDir", "gotestrunner"))
	pluginGenSrcCmd = pctx.StaticVariable("pluginGenSrcCmd", filepath.Join("$ToolDir", "loadplugins"))
	gobGenCmd       = pctx.StaticVariable("gobGenCmd", filepath.Join("$ToolDir", "gob_gen"))

	_ = pctx.VariableFunc("toybox", func(ctx blueprint.VariableFuncContext, config interface{}) (string, error) {
		return filepath.Join("prebuilts/build-tools", prebuiltos.PrebuiltOS(), "bin/toybox"), nil
	})

	parallelCompile = pctx.StaticVariable("parallelCompile", func() string {
		numCpu := runtime.NumCPU()
		// This will cause us to recompile all go programs if the
		// number of cpus changes. We don't get a lot of benefit from
		// higher values, so cap this to make it cheaper to move trees
		// between machines.
		if numCpu > 8 {
			numCpu = 8
		}
		return fmt.Sprintf("-c %d", numCpu)
	}())

	// We must explicitly use the $toybox path for utilities like cmp, rm, and mv in
	// bootstrap rules. Unlike downstream Soong rules (which are wrapped by sbox or
	// RuleBuilder with injected $PATHs), bootstrap rules execute raw commands.
	// Explicit paths guarantee execution hermeticity on remote bots (RBE) that
	// lack basic POSIX tools in their base image.
	compile = pctx.StaticRule("compile",
		blueprint.RuleParams{
			Command: "GOROOT='$goRoot' $compileCmd $parallelCompile -o $out.tmp " +
				"$debugFlags -p $pkgPath -trimpath $$(${toybox} pwd) -complete -importcfg $importcfg $embedFlags -pack $in && " +
				"if $toybox cmp --quiet $out.tmp $out; then $toybox rm $out.tmp; else $toybox mv -f $out.tmp $out; fi",
			CommandDeps: []string{"$compileCmd", "${toybox}"},
			Description: "compile $out",
			Restat:      true,
		},
		"pkgPath", "importcfg", "embedFlags")

	// See comment on compile rule for why $toybox is explicitly prefixed.
	link = pctx.StaticRule("link",
		blueprint.RuleParams{
			Command: "GOROOT='$goRoot' $linkCmd -o $out.tmp -importcfg $importcfg $in && " +
				"if $toybox cmp --quiet $out.tmp $out; then $toybox rm $out.tmp; else $toybox mv -f $out.tmp $out; fi",
			CommandDeps: []string{"$linkCmd", "${toybox}"},
			Description: "link $out",
			Restat:      true,
		},
		"importcfg")

	goTestMain = pctx.StaticRule("gotestmain",
		blueprint.RuleParams{
			Command:     "$goTestMainCmd -o $out -pkg $pkg $in",
			CommandDeps: []string{"$goTestMainCmd"},
			Description: "gotestmain $out",
		},
		"pkg")

	pluginGenSrc = pctx.StaticRule("pluginGenSrc",
		blueprint.RuleParams{
			Command:     "$pluginGenSrcCmd -o $out -p $pkg $plugins",
			CommandDeps: []string{"$pluginGenSrcCmd"},
			Description: "create $out",
		},
		"pkg", "plugins")

	verifySerializers = pctx.StaticRule("generateSerializers",
		blueprint.RuleParams{
			Command:     "${toybox} rm -f $out && $gobGenCmd -verify $in && ${toybox} touch $out",
			CommandDeps: []string{"$gobGenCmd", "${toybox}"},
			Description: "generate serializers $out",
		})

	test = pctx.StaticRule("test",
		blueprint.RuleParams{
			Command:     "$goTestRunnerCmd -p $pkgSrcDir -f $out -- $in -test.short",
			CommandDeps: []string{"$goTestRunnerCmd"},
			Description: "test $pkg",
		},
		"pkg", "pkgSrcDir")

	cp = pctx.StaticRule("cp",
		blueprint.RuleParams{
			Command:     "${toybox} cp -P $in $out",
			CommandDeps: []string{`${toybox}`},
			Description: "cp $out",
		},
		"generator")

	touch = pctx.StaticRule("touch",
		blueprint.RuleParams{
			Command:     "${toybox} touch $out",
			CommandDeps: []string{`${toybox}`},
			Description: "touch $out",
		},
		"depfile", "generator")

	cat = pctx.StaticRule("Cat",
		blueprint.RuleParams{
			Command: "${toybox} cat $in > $out.tmp && " +
				"if $toybox cmp --quiet $out.tmp $out; then $toybox rm $out.tmp; else $toybox mv -f $out.tmp $out; fi",
			CommandDeps: []string{`${toybox}`},
			Description: "concatenate files to $out",
			// This has to be restat because both the bootstrap build and the main soong build build the same
			// files, so the two ninja invocations would clobber each other. Restat works around that.
			Restat: true,
		})

	writeFile = pctx.StaticRule("writeFile",
		blueprint.RuleParams{
			Command: `$toybox echo -e -n $content > $out.tmp && ` +
				"if $toybox cmp --quiet $out.tmp $out; then $toybox rm $out.tmp; else $toybox mv -f $out.tmp $out; fi",
			CommandDeps: []string{`${toybox}`},
			Description: "writing file $out",
			// This has to be restat because both the bootstrap build and the main soong build build the same
			// files, so the two ninja invocations would clobber each other. Restat works around that.
			Restat: true,
		},
		"content")

	generateBuildNinja = pctx.StaticRule("build.ninja",
		blueprint.RuleParams{
			// NOTE: The spaces at EOL are important because otherwise Ninja would
			// omit all spaces between the different options.
			Command: `TOP="$$PWD" && ` +
				`BUILDER="$$(${toybox} realpath "$builder")" && ` +
				`TOYBOX="$$(${toybox} realpath "${toybox}")" && ` +
				`cd / && ` +
				`"$$TOYBOX" env -i $env "$$BUILDER" ` +
				`    --top "$$TOP" ` +
				`    --soong_out "$soongOutDir" ` +
				`    --out "$outDir" ` +
				`    $extra`,
			CommandDeps:     []string{"$builder", "${toybox}"},
			Description:     "$builder $out",
			Deps:            blueprint.DepsGCC,
			Depfile:         "$out.d",
			Restat:          true,
			SandboxDisabled: true,
		},
		"builder", "env", "extra", "pool")

	_ = pctx.VariableFunc("ToolDir", func(ctx blueprint.VariableFuncContext, config interface{}) (string, error) {
		return config.(BootstrapConfig).HostToolDir(), nil
	})
)

type builderContext interface {
	// Build creates a new ninja build statement.
	Build(pctx blueprint.PackageContext, params blueprint.BuildParams)

	// Config returns the config object that was passed to Context.PrepareBuildActions.
	Config() interface{}
}

var (
	// echoEscaper escapes a string such that passing it to "echo -e" will produce the input value.
	echoEscaper = strings.NewReplacer(
		`\`, `\\`, // First escape existing backslashes so they aren't interpreted by `echo -e`.
		"\n", `\n`, // Then replace newlines with \n
	)
)

// shardString takes a string and returns a slice of strings where the length of each one is
// at most shardSize.
func shardString(s string, shardSize int) []string {
	if len(s) == 0 {
		return nil
	}
	ret := make([]string, 0, (len(s)+shardSize-1)/shardSize)
	for len(s) > shardSize {
		ret = append(ret, s[0:shardSize])
		s = s[shardSize:]
	}
	if len(s) > 0 {
		ret = append(ret, s)
	}
	return ret
}

// writeFileRule creates a ninja rule to write contents to a file.  The contents will be
// escaped so that the file contains exactly the contents passed to the function.
func writeFileRule(ctx builderContext, outputFile string, content string) {
	// This is MAX_ARG_STRLEN subtracted with some safety to account for shell escapes
	const SHARD_SIZE = 131072 - 10000

	buildWriteFileRule := func(outputFile string, content string) {
		content = echoEscaper.Replace(content)
		content = proptools.NinjaEscape(proptools.ShellEscapeIncludingSpaces(content))
		if content == "" {
			content = "''"
		}
		ctx.Build(pctx, blueprint.BuildParams{
			Rule:        writeFile,
			Outputs:     []string{outputFile},
			Description: "write " + outputFile,
			Args: map[string]string{
				"content": content,
			},
		})
	}

	if len(content) > SHARD_SIZE {
		var chunks []string
		for i, c := range shardString(content, SHARD_SIZE) {
			tempPath := fmt.Sprintf("%s.%d", outputFile, i)
			buildWriteFileRule(tempPath, c)
			chunks = append(chunks, tempPath)
		}
		ctx.Build(pctx, blueprint.BuildParams{
			Rule:        cat,
			Inputs:      chunks,
			Outputs:     []string{outputFile},
			Description: "Merging to " + outputFile,
		})
		return
	}
	buildWriteFileRule(outputFile, content)
}

type pluginDependencyTag struct {
	blueprint.BaseDependencyTag
}

func (pluginDependencyTag) ExcludeFromVisibilityEnforcement() {}

type bootstrapDependencies interface {
	bootstrapDeps(ctx blueprint.BottomUpMutatorContext)
}

var PluginDepTag = pluginDependencyTag{}

type golangDependencyTag struct {
	blueprint.BaseDependencyTag
}

var golangDeptag = golangDependencyTag{}

func BootstrapDeps(ctx blueprint.BottomUpMutatorContext) {
	if pkg, ok := ctx.Module().(bootstrapDependencies); ok {
		pkg.bootstrapDeps(ctx)
	}
}

// @auto-generate: gob
type GoPackageArchiveInfo struct {
	PkgPath     string
	ArchiveFile string
}

// @auto-generate: gob
type PackageInfo struct {
	Archive     GoPackageArchiveInfo
	TestTargets []string
	DirectSrcs  []string

	TransitivePkgs depset.DepSet[GoPackageArchiveInfo]
	TransitiveSrcs depset.DepSet[string]
}

var PackageProvider = blueprint.NewProvider[*PackageInfo]()

// @auto-generate: gob
type BinaryInfo struct {
	IntermediatePath string
	InstallPath      string
	TestTargets      []string
}

var BinaryProvider = blueprint.NewProvider[*BinaryInfo]()

// @auto-generate: gob
type DocsPackageInfo struct {
	PkgPath string
	Srcs    []string
}

var DocsPackageProvider = blueprint.NewMutatorProvider[*DocsPackageInfo]("bootstrap_deps")

// A GoPackage is a module for building Go packages.
type GoPackage struct {
	blueprint.ModuleBase
	blueprint.SimpleName
	properties struct {
		Deps      []string
		PkgPath   string
		Srcs      []string
		TestSrcs  []string
		TestData  []string
		PluginFor []string
		EmbedSrcs []string
		// The visibility property is unused in blueprint, but exists so that soong
		// can add one and not have the bp files fail to parse during the bootstrap build.
		Visibility []string

		Darwin struct {
			Srcs     []string
			TestSrcs []string
		}
		Linux struct {
			Srcs     []string
			TestSrcs []string
		}
	}
}

func newGoPackageModuleFactory() func() (blueprint.Module, []interface{}) {
	return func() (blueprint.Module, []interface{}) {
		module := &GoPackage{}
		return module, []interface{}{&module.properties, &module.SimpleName.Properties}
	}
}

// Properties returns the list of property structs to be used for registering a wrapped module type.
func (g *GoPackage) Properties() []interface{} {
	return []interface{}{&g.properties}
}

func (g *GoPackage) DynamicDependencies(ctx blueprint.DynamicDependerModuleContext) {
	ctx.AddDependency(ctx.Module(), golangDeptag, g.properties.Deps...)
}

func (g *GoPackage) bootstrapDeps(ctx blueprint.BottomUpMutatorContext) {
	for _, plugin := range g.properties.PluginFor {
		ctx.AddReverseDependency(ctx.Module(), PluginDepTag, plugin)
	}
	blueprint.SetProvider(ctx, DocsPackageProvider, &DocsPackageInfo{
		PkgPath: g.properties.PkgPath,
		Srcs:    g.properties.Srcs,
	})
}

func (g *GoPackage) GenerateBuildActions(ctx blueprint.ModuleContext) {
	var (
		name       = ctx.ModuleName()
		hasPlugins = false
		pluginSrc  = ""
		genSrcs    = []string{}
	)

	if g.properties.PkgPath == "" {
		ctx.ModuleErrorf("module %s did not specify a valid pkgPath", name)
		return
	}

	pkgRoot := packageRoot(ctx)
	archiveFile := filepath.Join(pkgRoot,
		filepath.FromSlash(g.properties.PkgPath)+".a")

	ctx.VisitDirectDepsProxy(func(module blueprint.ModuleProxy) {
		if ctx.OtherModuleDependencyTag(module) == PluginDepTag {
			hasPlugins = true
		}
	})
	if hasPlugins {
		pluginSrc = filepath.Join(moduleGenSrcDir(ctx), "plugin.go")
		genSrcs = append(genSrcs, pluginSrc)
	}

	if hasPlugins && !buildGoPluginLoader(ctx, g.properties.PkgPath, pluginSrc) {
		return
	}

	var srcs, testSrcs []string
	if runtime.GOOS == "darwin" {
		srcs = append(g.properties.Srcs, g.properties.Darwin.Srcs...)
		testSrcs = append(g.properties.TestSrcs, g.properties.Darwin.TestSrcs...)
	} else if runtime.GOOS == "linux" {
		srcs = append(g.properties.Srcs, g.properties.Linux.Srcs...)
		testSrcs = append(g.properties.TestSrcs, g.properties.Linux.TestSrcs...)
	}

	testArchiveFile := filepath.Join(testRoot(ctx),
		filepath.FromSlash(g.properties.PkgPath)+".a")
	testResultFile := buildGoTest(ctx, testRoot(ctx), testArchiveFile,
		g.properties.PkgPath, srcs, genSrcs, testSrcs, g.properties.EmbedSrcs, g.properties.TestData)

	// Don't build for test-only packages
	if len(srcs) == 0 && len(genSrcs) == 0 {
		ctx.Build(pctx, blueprint.BuildParams{
			Rule:    touch,
			Outputs: []string{archiveFile},
		})
		return
	}

	directPackages, transitivePackages, depsSrcs := collectGoDeps(ctx)

	buildGoPackage(ctx, pkgRoot, g.properties.PkgPath, archiveFile,
		srcs, genSrcs, g.properties.EmbedSrcs, directPackages, depsSrcs.ToList())

	blueprint.SetProvider(ctx, PackageProvider, &PackageInfo{
		Archive: GoPackageArchiveInfo{
			PkgPath:     g.properties.PkgPath,
			ArchiveFile: archiveFile,
		},
		TestTargets: testResultFile,
		DirectSrcs:  pathtools.PrefixPaths(srcs, ctx.ModuleDir()),

		TransitivePkgs: transitivePackages,
		TransitiveSrcs: depsSrcs,
	})
}

func collectGoDeps(ctx blueprint.ModuleContext) (directPackages []GoPackageArchiveInfo,
	transitivePackages depset.DepSet[GoPackageArchiveInfo], transitiveSrcs depset.DepSet[string]) {

	transitivePackagesBuilder := depset.NewBuilder[GoPackageArchiveInfo](depset.POSTORDER)
	transitiveSrcsBuilder := depset.NewBuilder[string](depset.POSTORDER)

	ctx.VisitDirectDepsProxy(func(module blueprint.ModuleProxy) {
		tag := ctx.OtherModuleDependencyTag(module)
		if tag != golangDeptag && tag != PluginDepTag {
			return
		}
		if info, ok := blueprint.OtherModuleProvider(ctx, module, PackageProvider); ok {
			directPackages = append(directPackages, info.Archive)
			transitivePackagesBuilder.Direct(info.Archive).Transitive(info.TransitivePkgs)
			transitiveSrcsBuilder.Direct(info.DirectSrcs...).Transitive(info.TransitiveSrcs)
		}
	})

	transitivePackages = transitivePackagesBuilder.Build()
	transitiveSrcs = transitiveSrcsBuilder.Build()
	return
}

// buildVerifySerializers creates a rule to verify that the serializers for the package are up to date.
// It takes transitiveSrcs (sources from dependencies) as implicit dependencies to ensure that
// a change in any dependency's source code will re-trigger the verification of this package's serializers,
// ensuring correct incremental builds.
func buildVerifySerializers(ctx blueprint.ModuleContext, outputFile string, srcs []string, transitiveSrcs []string, archiveFile string) {
	var srcPaths []string
	for _, src := range srcs {
		srcPaths = append(srcPaths, filepath.Join(moduleSrcDir(ctx), src))
	}

	ctx.Build(pctx, blueprint.BuildParams{
		Rule:      verifySerializers,
		Inputs:    srcPaths,
		Implicits: append([]string{archiveFile}, transitiveSrcs...),
		Outputs:   []string{outputFile},
	})
}

// A GoBinary is a module for building executable binaries from Go sources.
type GoBinary struct {
	blueprint.ModuleBase
	blueprint.SimpleName
	properties struct {
		Deps           []string
		Srcs           []string
		TestSrcs       []string
		TestData       []string
		EmbedSrcs      []string
		PrimaryBuilder bool
		Default        bool
		// The visibility property is unused in blueprint, but exists so that soong
		// can add one and not have the bp files fail to parse during the bootstrap build.
		Visibility []string

		Darwin struct {
			Srcs     []string
			TestSrcs []string
		}
		Linux struct {
			Srcs     []string
			TestSrcs []string
		}
		Runtime_host_tool_deps []string
	}

	installPath string

	// skipInstall can be set to true by a module type that wraps GoBinary to skip the install rule,
	// allowing the wrapping module type to create the install rule itself.
	skipInstall bool

	// outputFile is set to the path to the intermediate output file.
	outputFile string
}

func newGoBinaryModuleFactory() func() (blueprint.Module, []interface{}) {
	return func() (blueprint.Module, []interface{}) {
		module := &GoBinary{}
		return module, []interface{}{&module.properties, &module.SimpleName.Properties}
	}
}

func (g *GoBinary) DynamicDependencies(ctx blueprint.DynamicDependerModuleContext) {
	ctx.AddDependency(ctx.Module(), golangDeptag, g.properties.Deps...)
}

func (g *GoBinary) bootstrapDeps(ctx blueprint.BottomUpMutatorContext) {
	if g.properties.PrimaryBuilder {
		blueprint.SetProvider(ctx, PrimaryBuilderProvider, PrimaryBuilderInfo{})
	}
}

// IntermediateFile returns the path to the final linked intermedate file.
func (g *GoBinary) IntermediateFile() string {
	return g.outputFile
}

// SetSkipInstall is called by module types that wrap GoBinary to skip the install rule,
// allowing the wrapping module type to create the install rule itself.
func (g *GoBinary) SetSkipInstall() {
	g.skipInstall = true
}

// Properties returns the list of property structs to be used for registering a wrapped module type.
func (g *GoBinary) Properties() []interface{} {
	return []interface{}{&g.properties}
}

func (g *GoBinary) GenerateBuildActions(ctx blueprint.ModuleContext) {
	var (
		name            = ctx.ModuleName()
		objDir          = packageRoot(ctx)
		archiveFile     = filepath.Join(objDir, name+".a")
		testArchiveFile = filepath.Join(testRoot(ctx), name+".a")
		aoutFile        = filepath.Join(objDir, name)
		hasPlugins      = false
		pluginSrc       = ""
		genSrcs         = []string{}
	)

	if !g.skipInstall {
		g.installPath = filepath.Join(ctx.Config().(BootstrapConfig).HostToolDir(), name)
	}

	ctx.VisitDirectDepsProxy(func(module blueprint.ModuleProxy) {
		if ctx.OtherModuleDependencyTag(module) == PluginDepTag {
			hasPlugins = true
		}
	})
	if hasPlugins {
		pluginSrc = filepath.Join(moduleGenSrcDir(ctx), "plugin.go")
		genSrcs = append(genSrcs, pluginSrc)
	}

	if hasPlugins && !buildGoPluginLoader(ctx, "main", pluginSrc) {
		return
	}

	var srcs, testSrcs []string
	if runtime.GOOS == "darwin" {
		srcs = append(g.properties.Srcs, g.properties.Darwin.Srcs...)
		testSrcs = append(g.properties.TestSrcs, g.properties.Darwin.TestSrcs...)
	} else if runtime.GOOS == "linux" {
		srcs = append(g.properties.Srcs, g.properties.Linux.Srcs...)
		testSrcs = append(g.properties.TestSrcs, g.properties.Linux.TestSrcs...)
	}

	testResultFile := buildGoTest(ctx, testRoot(ctx), testArchiveFile,
		name, srcs, genSrcs, testSrcs, g.properties.EmbedSrcs, g.properties.TestData)

	directPackages, transitivePackages, transitiveSrcs := collectGoDeps(ctx)

	buildGoPackage(ctx, objDir, "main", archiveFile, srcs, genSrcs, g.properties.EmbedSrcs, directPackages, transitiveSrcs.ToList())

	linkImportcfgFile := aoutFile + ".importcfg"
	linkDeps := buildImportcfgFile(ctx, linkImportcfgFile, transitivePackages.ToList(), true)
	linkDeps = append(linkDeps, linkImportcfgFile)

	ctx.Build(pctx, blueprint.BuildParams{
		Rule:      link,
		Outputs:   []string{aoutFile},
		Inputs:    []string{archiveFile},
		Implicits: linkDeps,
		Args: map[string]string{
			"importcfg": linkImportcfgFile,
		},
	})

	g.outputFile = aoutFile

	var validations []string
	if ctx.Config().(BootstrapConfig).RunGoTests() {
		validations = testResultFile
	}

	if !g.skipInstall {
		ctx.Build(pctx, blueprint.BuildParams{
			Rule:        cp,
			Outputs:     []string{g.installPath},
			Inputs:      []string{aoutFile},
			Validations: validations,
			Default:     g.properties.Default,
		})
	}

	blueprint.SetProvider(ctx, BinaryProvider, &BinaryInfo{
		IntermediatePath: g.outputFile,
		InstallPath:      g.installPath,
		TestTargets:      testResultFile,
	})
}

func buildGoPluginLoader(ctx blueprint.ModuleContext, pkgPath, pluginSrc string) bool {
	ret := true

	var pluginPaths []string
	ctx.VisitDirectDepsProxy(func(module blueprint.ModuleProxy) {
		if ctx.OtherModuleDependencyTag(module) == PluginDepTag {
			if info, ok := blueprint.OtherModuleProvider(ctx, module, PackageProvider); ok {
				pluginPaths = append(pluginPaths, info.Archive.PkgPath)
			}
		}
	})

	ctx.Build(pctx, blueprint.BuildParams{
		Rule:    pluginGenSrc,
		Outputs: []string{pluginSrc},
		Args: map[string]string{
			"pkg":     pkgPath,
			"plugins": strings.Join(pluginPaths, " "),
		},
	})

	return ret
}

func generateEmbedcfgFile(ctx blueprint.ModuleContext, files []string, srcDir string, embedcfgFile string) {
	embedcfg := struct {
		Patterns map[string][]string
		Files    map[string]string
	}{
		make(map[string][]string, len(files)),
		make(map[string]string, len(files)),
	}

	for _, file := range files {
		embedcfg.Patterns[file] = []string{file}
		embedcfg.Files[file] = filepath.Join(srcDir, file)
	}

	embedcfgData, err := json.Marshal(&embedcfg)
	if err != nil {
		ctx.ModuleErrorf("Failed to marshal embedcfg data: %s", err.Error())
	}

	writeFileRule(ctx, embedcfgFile, string(embedcfgData))
}

func buildImportcfgFile(ctx builderContext, out string, packages []GoPackageArchiveInfo, includeStdlib bool) []string {
	seen := make(map[string]string)
	var errors []string
	uniquePackages := make([]GoPackageArchiveInfo, 0, len(packages))
	for _, dep := range packages {
		if _, ok := seen[dep.PkgPath]; !ok {
			seen[dep.PkgPath] = dep.ArchiveFile
			uniquePackages = append(uniquePackages, dep)
		} else if seen[dep.PkgPath] == dep.ArchiveFile {
			// Ignore duplicate packages for now. One example of a duplicate is soong_build depends
			// on soong-provenance, but soong-provenance is a plugin_for soong_build. We should change
			// go compilation so that plugin_for dependencies are not used for compilation, only linking.
		} else if strings.Contains(dep.PkgPath, "mediatek") || strings.Contains(dep.PkgPath, "bob-build") {
			// Some vendors have multiple modules that use the same go package name, ignore them for now.
		} else {
			errors = append(errors, fmt.Sprintf("Duplicate pkgpath %s for output file %s found:\n  %s\n  %s", dep.PkgPath, out, seen[dep.PkgPath], dep.ArchiveFile))
		}
	}
	if len(errors) > 0 {
		panic(strings.Join(errors, "\n"))
	}
	packages = uniquePackages

	deps := make([]string, 0, len(packages))
	contentsLen := 0
	for _, dep := range packages {
		contentsLen += len(dep.PkgPath) + len(dep.ArchiveFile) + 14
	}
	var importcfgContents strings.Builder
	importcfgContents.Grow(contentsLen)
	for _, dep := range packages {
		deps = append(deps, dep.ArchiveFile)
		importcfgContents.WriteString("packagefile ")
		importcfgContents.WriteString(dep.PkgPath)
		importcfgContents.WriteString("=")
		importcfgContents.WriteString(dep.ArchiveFile)
		importcfgContents.WriteString("\n")
	}
	if importcfgContents.Len() != contentsLen {
		panic("Invalid length calculation")
	}

	if includeStdlib {
		stdlibFile, stdlibDeps := stdlibImportcfgPath(ctx.Config().(BootstrapConfig))
		tmpFile := out + ".without_stdlib"
		writeFileRule(ctx, tmpFile, importcfgContents.String())
		ctx.Build(pctx, blueprint.BuildParams{
			Rule:    cat,
			Outputs: []string{out},
			Inputs:  []string{tmpFile, stdlibFile},
		})
		deps = append(deps, stdlibDeps)
		return deps
	} else {
		writeFileRule(ctx, out, importcfgContents.String())
	}
	return deps
}

func buildGoPackage(ctx blueprint.ModuleContext, pkgRoot string,
	pkgPath string, archiveFile string, srcs []string, genSrcs []string, embedSrcs []string,
	directDeps []GoPackageArchiveInfo, transitiveSrcs []string) {

	var deps []string

	importcfgFile := archiveFile + ".importcfg"
	deps = append(deps, buildImportcfgFile(ctx, importcfgFile, directDeps, true)...)
	deps = append(deps, importcfgFile)

	srcDir := moduleSrcDir(ctx)
	srcFiles := pathtools.PrefixPaths(srcs, srcDir)
	srcFiles = append(srcFiles, genSrcs...)

	compileArgs := map[string]string{
		"pkgPath":   pkgPath,
		"importcfg": importcfgFile,
	}

	if len(embedSrcs) > 0 {
		embedcfgFile := archiveFile + ".embedcfg"
		generateEmbedcfgFile(ctx, embedSrcs, srcDir, embedcfgFile)
		compileArgs["embedFlags"] = "-embedcfg " + embedcfgFile
		deps = append(deps, embedcfgFile)
		deps = append(deps, pathtools.PrefixPaths(embedSrcs, srcDir)...)
	}

	var validations []string

	if ctx.Config().(BootstrapConfig).IsBootstrap() {
		verifySerializers := archiveFile + ".verify_serializers"
		buildVerifySerializers(ctx, verifySerializers, srcs, transitiveSrcs, archiveFile)
		validations = append(validations, verifySerializers)
	}

	ctx.Build(pctx, blueprint.BuildParams{
		Rule:        compile,
		Outputs:     []string{archiveFile},
		Inputs:      srcFiles,
		Implicits:   deps,
		Args:        compileArgs,
		Validations: validations,
	})
}

func buildGoTest(ctx blueprint.ModuleContext, testRoot, testPkgArchive,
	pkgPath string, srcs, genSrcs, testSrcs []string, embedSrcs []string, testData []string) []string {

	var testDeps []string
	ctx.VisitDirectDepsProxy(func(module blueprint.ModuleProxy) {
		tag := ctx.OtherModuleDependencyTag(module)
		if tag != golangDeptag && tag != PluginDepTag {
			return
		}
		if info, ok := blueprint.OtherModuleProvider(ctx, module, PackageProvider); ok {
			testDeps = append(testDeps, info.TestTargets...)
		}
	})

	if len(testSrcs) == 0 {
		if len(testDeps) > 0 {
			testDependencies := filepath.Join(testRoot, "test.dependencies")
			ctx.Build(pctx, blueprint.BuildParams{
				Rule:        touch,
				Outputs:     []string{testDependencies},
				Validations: testDeps,
			})
			return []string{testDependencies}
		}
		return nil
	}

	srcDir := moduleSrcDir(ctx)
	testFiles := pathtools.PrefixPaths(testSrcs, srcDir)

	var testDataPaths []string
	for _, pattern := range testData {
		paths, err := ctx.Glob(pathtools.GlobArgs{Pattern: filepath.Join(srcDir, pattern)})
		if err != nil {
			panic(err)
		}
		// Downstream build engines (Ninja/Siso) do not support standard directories as direct inputs.
		// Siso's action sandboxing layer explicitly aborts mounting if an input resolves to a standard directory.
		// Therefore, we filter out standard directories (ending with '/') while retaining files and directory symlinks.
		for _, p := range paths {
			if !strings.HasSuffix(p, "/") {
				testDataPaths = append(testDataPaths, p)
			}
		}
	}

	mainFile := filepath.Join(testRoot, "test.go")
	testArchive := filepath.Join(testRoot, "test.a")
	testBinary := filepath.Join(testRoot, "test")
	testPassed := filepath.Join(testRoot, "test.passed")

	directPackages, transitivePackages, transitiveSrcs := collectGoDeps(ctx)

	buildGoPackage(ctx, testRoot, pkgPath, testPkgArchive,
		append(srcs, testSrcs...), genSrcs, embedSrcs, directPackages, transitiveSrcs.ToList())

	ctx.Build(pctx, blueprint.BuildParams{
		Rule:    goTestMain,
		Outputs: []string{mainFile},
		Inputs:  testFiles,
		Args: map[string]string{
			"pkg": pkgPath,
		},
	})

	testMainImportcfg := testArchive + ".importcfg"
	compileMainDeps := buildImportcfgFile(ctx, testMainImportcfg, []GoPackageArchiveInfo{{
		PkgPath:     pkgPath,
		ArchiveFile: testPkgArchive,
	}}, true)
	compileMainDeps = append(compileMainDeps, testMainImportcfg)

	ctx.Build(pctx, blueprint.BuildParams{
		Rule:      compile,
		Outputs:   []string{testArchive},
		Inputs:    []string{mainFile},
		Implicits: compileMainDeps,
		Args: map[string]string{
			"pkgPath":   "main",
			"importcfg": testMainImportcfg,
		},
	})

	transitivePackages2 := append(transitivePackages.ToList(), GoPackageArchiveInfo{
		PkgPath:     pkgPath,
		ArchiveFile: testPkgArchive,
	})

	linkImportcfgFile := testBinary + ".importcfg"
	linkDeps := buildImportcfgFile(ctx, linkImportcfgFile, transitivePackages2, true)
	linkDeps = append(linkDeps, linkImportcfgFile)

	ctx.Build(pctx, blueprint.BuildParams{
		Rule:      link,
		Outputs:   []string{testBinary},
		Inputs:    []string{testArchive},
		Implicits: linkDeps,
		Args: map[string]string{
			"importcfg": linkImportcfgFile,
		},
	})

	testArgs := map[string]string{
		"pkg":       pkgPath,
		"pkgSrcDir": filepath.Dir(testFiles[0]),
	}

	ctx.Build(pctx, blueprint.BuildParams{
		Rule:    test,
		Outputs: []string{testPassed},
		Inputs:  []string{testBinary},
		// We mount a single test source file (testSrcFiles[0]) as an implicit input to the test action.
		// While Go test binaries are self-contained and do not read source files at runtime, mounting at least
		// one package file is structurally required to force Siso/nsjail to create the physical package source
		// directory (srcDir) inside the sandbox container overlay. Without this, modules whose testData assets reside
		// exclusively outside their package directory (e.g., ../examples/) crash on Chdir during test initialization.
		Implicits:   append(append(testDataPaths, prebuiltBuildTools(ctx)...), testFiles[0]),
		Validations: testDeps,
		Args:        testArgs,
	})

	return []string{testPassed}
}

var PrimaryBuilderProvider = blueprint.NewMutatorProvider[PrimaryBuilderInfo]("bootstrap_deps")

// @auto-generate: gob
type PrimaryBuilderInfo struct{}

type singleton struct {
}

func newSingletonFactory() func() blueprint.Singleton {
	return func() blueprint.Singleton {
		return &singleton{}
	}
}

func (s *singleton) GenerateBuildActions(ctx blueprint.SingletonContext) {

	createStdlibImportcfg(ctx)

	// Find the module that's marked as the "primary builder", which means it's
	// creating the binary that we'll use to generate the non-bootstrap
	// build.ninja file.
	var primaryBuilders []string
	// blueprintTools contains blueprint go binaries that will be built in StageMain
	var blueprintTools []string
	// blueprintTools contains the test outputs of go tests that can be run in StageMain
	var blueprintTests []string
	// blueprintGoPackages contains all blueprint go packages that can be built in StageMain
	var blueprintGoPackages []string
	ctx.VisitAllModuleProxies(func(module blueprint.ModuleProxy) {
		if ctx.IsPrimaryModule(module) {
			if binaryInfo, ok := blueprint.SingletonModuleProvider(ctx, module, BinaryProvider); ok {
				if binaryInfo.InstallPath != "" {
					blueprintTools = append(blueprintTools, binaryInfo.InstallPath)
				}
				blueprintTests = append(blueprintTests, binaryInfo.TestTargets...)
				if _, ok := blueprint.SingletonModuleProvider(ctx, module, PrimaryBuilderProvider); ok {
					primaryBuilders = append(primaryBuilders, binaryInfo.InstallPath)
				}
			}

			if packageInfo, ok := blueprint.SingletonModuleProvider(ctx, module, PackageProvider); ok {
				blueprintGoPackages = append(blueprintGoPackages, packageInfo.Archive.ArchiveFile)
				blueprintTests = append(blueprintTests, packageInfo.TestTargets...)
			}
		}
	})

	var primaryBuilderCmdlinePrefix []string
	var primaryBuilderFile string

	if len(primaryBuilders) == 0 {
		ctx.Errorf("no primary builder module present")
		return
	} else if len(primaryBuilders) > 1 {
		ctx.Errorf("multiple primary builder modules present: %q", primaryBuilders)
		return
	} else {
		primaryBuilderFile = primaryBuilders[0]
	}

	ctx.SetOutDir(pctx, "${outDir}")

	for _, subninja := range ctx.Config().(BootstrapConfig).Subninjas() {
		ctx.AddSubninja(subninja)
	}

	for _, i := range ctx.Config().(BootstrapConfig).PrimaryBuilderInvocations() {
		flags := make([]string, 0)
		flags = append(flags, primaryBuilderCmdlinePrefix...)
		flags = append(flags, i.Args...)

		pool := ""
		if i.Console {
			pool = "console"
		}

		envAssignments := ""
		for k, v := range i.Env {
			// NB: This is rife with quoting issues but we don't care because we trust
			// soong_ui to not abuse this facility too much
			envAssignments += k + "=" + v + " "
		}

		// Build the main build.ninja
		ctx.Build(pctx, blueprint.BuildParams{
			Rule:      generateBuildNinja,
			Outputs:   i.Outputs,
			Inputs:    i.Inputs,
			Implicits: i.Implicits,
			OrderOnly: i.OrderOnlyInputs,
			Args: map[string]string{
				"builder": primaryBuilderFile,
				"env":     envAssignments,
				"extra":   strings.Join(flags, " "),
				"pool":    pool,
			},
			Description: i.Description,
		})
	}

	// Add a phony target for building various tools that are part of blueprint
	if len(blueprintTools) > 0 {
		ctx.Build(pctx, blueprint.BuildParams{
			Rule:    blueprint.Phony,
			Outputs: []string{"blueprint_tools"},
			Inputs:  blueprintTools,
		})
	}

	// Add a phony target for running various tests that are part of blueprint
	ctx.Build(pctx, blueprint.BuildParams{
		Rule:    blueprint.Phony,
		Outputs: []string{"blueprint_tests"},
		Inputs:  blueprintTests,
	})

	// Add a phony target for running go tests
	ctx.Build(pctx, blueprint.BuildParams{
		Rule:    blueprint.Phony,
		Outputs: []string{"blueprint_go_packages"},
		Inputs:  blueprintGoPackages,
	})
}

func (s *singleton) IncrementalSupported() bool {
	return false
}

// packageRoot returns the module-specific package root directory path.  This
// directory is where the final package .a files are output and where dependant
// modules search for this package via -I arguments.
func packageRoot(ctx blueprint.ModuleContext) string {
	toolDir := ctx.Config().(BootstrapConfig).HostToolDir()
	return filepath.Join(toolDir, "go", ctx.ModuleName(), ctx.ModuleSubDir(), "pkg")
}

// testRoot returns the module-specific package root directory path used for
// building tests. The .a files generated here will include everything from
// packageRoot, plus the test-only code.
func testRoot(ctx blueprint.ModuleContext) string {
	toolDir := ctx.Config().(BootstrapConfig).HostToolDir()
	return filepath.Join(toolDir, "go", ctx.ModuleName(), ctx.ModuleSubDir(), "test")
}

// moduleSrcDir returns the path of the directory that all source file paths are
// specified relative to.
func moduleSrcDir(ctx blueprint.ModuleContext) string {
	return ctx.ModuleDir()
}

// moduleGenSrcDir returns the module-specific generated sources path.
func moduleGenSrcDir(ctx blueprint.ModuleContext) string {
	toolDir := ctx.Config().(BootstrapConfig).HostToolDir()
	return filepath.Join(toolDir, "go", ctx.ModuleName(), ctx.ModuleSubDir(), "gen")
}

// prebuiltBuildTools stages host tools as implicit dependencies for Go unit tests.
// While tests invoking simple utilities could use internal Go helper processes, integration suites
// (e.g., proptools shell escaping tests) explicitly run external subshells (/bin/sh) with custom
// commands to validate string parsing. Staging these prebuilts—including their corresponding lib64/
// shared libraries to resolve dynamic dependencies—ensures execution hermeticity inside minimal
// nsjail containers lacking base POSIX utilities.
func prebuiltBuildTools(ctx blueprint.ModuleContext) []string {
	var tools []string
	os := prebuiltos.PrebuiltOS()
	for _, pattern := range []string{
		"prebuilts/build-tools/path/" + os + "/*",
		"prebuilts/build-tools/" + os + "/bin/*",
		"prebuilts/build-tools/" + os + "/lib64/*",
	} {
		paths, err := ctx.Glob(pathtools.GlobArgs{Pattern: pattern})
		if err != nil {
			panic(err)
		}
		for _, p := range paths {
			if !strings.HasSuffix(p, "/") {
				tools = append(tools, p)
			}
		}
	}
	return tools
}

func createStdlibImportcfg(ctx blueprint.SingletonContext) {
	goroot := goRoot()
	osArch := runtime.GOOS + "_" + runtime.GOARCH
	stdlibRoot := filepath.Join(goroot, "pkg", osArch)

	glob := filepath.Join(stdlibRoot, "**/*.a")
	files, err := ctx.Glob(pathtools.GlobArgs{Pattern: glob})
	if err != nil {
		ctx.Errorf("Failed to glob %s: %s", glob, err)
		return
	}

	var pkgs []GoPackageArchiveInfo
	for _, f := range files {
		rel, err := filepath.Rel(stdlibRoot, f)
		if err != nil || !filepath.IsLocal(rel) {
			ctx.Errorf("Failed to get relative path for %s: %s", f, err)
			continue
		}
		// Go import paths always use forward slashes, even on Windows.
		rel = strings.ReplaceAll(rel, `\`, `/`)
		pkgPath := strings.TrimSuffix(rel, ".a")
		pkgs = append(pkgs, GoPackageArchiveInfo{
			PkgPath:     pkgPath,
			ArchiveFile: f,
		})
	}

	file, phony := stdlibImportcfgPath(ctx.Config().(BootstrapConfig))
	deps := buildImportcfgFile(ctx, file, pkgs, false)

	ctx.Build(pctx, blueprint.BuildParams{
		Rule:    blueprint.Phony,
		Outputs: []string{phony},
		Inputs:  deps,
	})
}

func stdlibImportcfgPath(config BootstrapConfig) (string, string) {
	return filepath.Join(config.SoongOutDir(), "stdlib.importcfg"), "stdlibImportcfgDeps"
}

package main

import (
	cryptolib "Tokype/TokypeLib/crypto"
	filelib "Tokype/TokypeLib/file"
	mathlib "Tokype/TokypeLib/math"
	oslib "Tokype/TokypeLib/os"
	randomlib "Tokype/TokypeLib/random"
	stringlib "Tokype/TokypeLib/sting"
	timelib "Tokype/TokypeLib/time"
	"Tokype/ast"
	"Tokype/bytecode"
	"Tokype/compiler"
	"Tokype/diagnostic"
	"Tokype/ffi"
	"Tokype/lexer"
	"Tokype/optimizer"
	"Tokype/parser"
	"Tokype/vm"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"runtime/debug"
)

var libRegistry = map[string]map[string]interface{}{
	"math": {
		"sin":   mathlib.Sin,
		"cos":   mathlib.Cos,
		"tan":   mathlib.Tan,
		"asin":  mathlib.Asin,
		"acos":  mathlib.Acos,
		"atan":  mathlib.Atan,
		"atan2": mathlib.Atan2,
		"sqrt":  mathlib.Sqrt,
		"cbrt":  mathlib.Cbrt,
		"pow":   mathlib.Pow,
		"hypot": mathlib.Hypot,
		"abs":   mathlib.Abs,
		"floor": mathlib.Floor,
		"ceil":  mathlib.Ceil,
		"round": mathlib.Round,
		"trunc": mathlib.Trunc,
		"log":   mathlib.Log,
		"log2":  mathlib.Log2,
		"log10": mathlib.Log10,
		"exp":   mathlib.Exp,
		"mod":   mathlib.Mod,
		"min":   mathlib.Min,
		"max":   mathlib.Max,
		"clamp": mathlib.Clamp,
		"sign":  mathlib.Sign,
		"isnan": mathlib.IsNaN,
		"isinf": mathlib.IsInf,
		"inf":   mathlib.Inf,
		"pi":    mathlib.Pi,
		"e":     mathlib.E,
		"sqrt2": mathlib.Sqrt2,
	},
	"strings": {
		"upper":      stringlib.Upper,
		"lower":      stringlib.Lower,
		"trim":       stringlib.Trim,
		"trimleft":   stringlib.TrimLeft,
		"trimright":  stringlib.TrimRight,
		"trimprefix": stringlib.TrimPrefix,
		"trimsuffix": stringlib.TrimSuffix,
		"contains":   stringlib.Contains,
		"hasprefix":  stringlib.HasPrefix,
		"hassuffix":  stringlib.HasSuffix,
		"replace":    stringlib.Replace,
		"index":      stringlib.Index,
		"lastindex":  stringlib.LastIndex,
		"count":      stringlib.Count,
		"repeat":     stringlib.Repeat,
		"totitle":    stringlib.ToTitle,
	},
	"os": {
		"getenv":    oslib.Getenv,
		"setenv":    oslib.Setenv,
		"exit":      oslib.Exit,
		"hostname":  oslib.Hostname,
		"getwd":     oslib.Getwd,
		"mkdir":     oslib.Mkdir,
		"mkdirall":  oslib.MkdirAll,
		"removeall": oslib.RemoveAll,
		"rename":    oslib.Rename,
	},
	"file": {
		"read":   filelib.Read,
		"write":  filelib.Write,
		"append": filelib.Append,
		"exists": filelib.Exists,
		"remove": filelib.Remove,
		"size":   filelib.Size,
		"isdir":  filelib.IsDir,
		"copy":   filelib.Copy,
		"move":   filelib.Move,
		"abs":    filelib.Abs,
		"base":   filelib.Base,
		"dir":    filelib.Dir,
		"ext":    filelib.Ext,
	},
	"time": {
		"now":     timelib.Now,
		"now_ms":  timelib.NowMs,
		"sleep":   timelib.Sleep,
		"unix":    timelib.Unix,
		"format":  timelib.Format,
		"parse":   timelib.Parse,
		"year":    timelib.Year,
		"month":   timelib.Month,
		"day":     timelib.Day,
		"hour":    timelib.Hour,
		"minute":  timelib.Minute,
		"second":  timelib.Second,
		"weekday": timelib.Weekday,
		"yearday": timelib.YearDay,
		"add":     timelib.Add,
		"sub":     timelib.Sub,
		"since":   timelib.Since,
	},
	"random": {
		"int":       randomlib.Int,
		"int_range": randomlib.IntRange,
		"float":     randomlib.Float,
	},
	"crypto": {
		"md5":              cryptolib.MD5,
		"sha256":           cryptolib.SHA256,
		"hmac_sha256":      cryptolib.HMACSHA256,
		"base64_encode":    cryptolib.Base64Encode,
		"base64_decode":    cryptolib.Base64Decode,
		"base64url_encode": cryptolib.Base64URLEncode,
		"base64url_decode": cryptolib.Base64URLDecode,
		"hex_encode":       cryptolib.HexEncode,
		"hex_decode":       cryptolib.HexDecode,
	},
	"conv": ffi.ConvFuncs(),
}

const Version = "0.0.4"

type HelperConfig struct {
	Limit    int64    `json:"limit"`
	Mem      int64    `json:"mem"`
	MaxDepth int      `json:"max_depth"`
	Libs     []string `json:"libs"`
}

func loadHelperConfig(dir string) HelperConfig {
	var cfg HelperConfig
	data, err := os.ReadFile(filepath.Join(dir, "TokypeHelper.json"))
	if err != nil {
		return cfg
	}
	json.Unmarshal(data, &cfg)
	return cfg
}

func cacheDir() string {
	home, err := os.UserHomeDir()
	if err != nil {
		home = "."
	}
	switch runtime.GOOS {
	case "windows":
		if la := os.Getenv("LOCALAPPDATA"); la != "" {
			return filepath.Join(la, "tokype", "libs")
		}
	case "darwin":
		return filepath.Join(home, "Library", "Caches", "tokype", "libs")
	default:
		if xdg := os.Getenv("XDG_CACHE_HOME"); xdg != "" {
			return filepath.Join(xdg, "tokype", "libs")
		}
		return filepath.Join(home, ".cache", "tokype", "libs")
	}
	return filepath.Join(home, ".tokype", "libs")
}

func NativeLib(name string) bool {
	return filepath.Ext(name) == ".dll" ||
		filepath.Ext(name) == ".so" ||
		filepath.Ext(name) == ".dylib"
}

func main() {
	debug.SetMemoryLimit(50 * 1024 * 1024)
	debug.SetGCPercent(20)

	if len(os.Args) < 2 {
		fmt.Println("Usage: tokype <file.tp>")
		return
	}

	if os.Args[1] == "version" {
		fmt.Printf("Tokype version %s\n", Version)
		return
	}
	if os.Args[1] == "help" {
		fmt.Println("tokype <file>       - run tokype script")
		fmt.Println("tokype help         - show this help")
		fmt.Println("tokype version      - show version")
		fmt.Println("tokype license      - show license")
		fmt.Println("tokype ast <file>   - show AST without execution")
		fmt.Println("tokype bc <file>    - show bytecode before/after optimization")
		fmt.Println()
		fmt.Println("Project config: TokypeHelper.json (limit, mem, libs)")
		fmt.Println("Library manager: tokyport")
		return
	}
	if os.Args[1] == "license" {
		exePath, err := os.Executable()
		if err != nil {
			fmt.Println("Error retrieving program path:", err)
			return
		}
		exeDir := filepath.Dir(exePath)
		licensePath := filepath.Join(exeDir, "License")
		data, err := os.ReadFile(licensePath)
		if err != nil {
			fmt.Println("Error reading license file:", err)
			return
		}
		fmt.Println(string(data))
		return
	}
	if os.Args[1] == "ast" {
		if len(os.Args) < 3 {
			fmt.Println("Usage: tokype ast <file.tp>")
			return
		}
		filePath := os.Args[2]
		data, err := os.ReadFile(filePath)
		if err != nil {
			fmt.Printf("Error reading file: %v\n", err)
			return
		}
		code := string(data)
		l := lexer.NewLexer(code)
		p := parser.NewParser(l)
		program := p.ParseProgram()
		if len(p.Errors()) > 0 {
			fmt.Println("Parser errors:")
			for _, err := range p.Errors() {
				fmt.Printf("  %s\n", err)
			}
			return
		}
		optimizedProgram := optimizer.OptimizeAST(program, filepath.Dir(filePath))
		fmt.Println(optimizedProgram.String())
		return
	}
	if os.Args[1] == "bc" {
		if len(os.Args) < 3 {
			fmt.Println("Usage: tokype bc <file.tp>")
			return
		}
		filePath := os.Args[2]
		data, err := os.ReadFile(filePath)
		if err != nil {
			fmt.Printf("Error reading file: %v\n", err)
			return
		}
		code := string(data)
		l := lexer.NewLexer(code)
		p := parser.NewParser(l)
		program := p.ParseProgram()
		if len(p.Errors()) > 0 {
			fmt.Println("Parser errors:")
			for _, err := range p.Errors() {
				fmt.Printf("  %s\n", err)
			}
			return
		}
		optimizedProgram := optimizer.OptimizeAST(program, filepath.Dir(filePath))
		comp := compiler.NewCompiler()
		comp.CompileProgram(optimizedProgram)
		protos := optimizer.OptimizeBytecode(comp.Protos())
		dumpProtos(protos)
		return
	}

	scriptPath := os.Args[1]
	data, err := os.ReadFile(scriptPath)
	if err != nil {
		fmt.Printf("Error reading file: %v\n", err)
		return
	}

	code := string(data)

	var diags diagnostic.List

	scriptDir := filepath.Dir(scriptPath)
	cfg := loadHelperConfig(scriptDir)

	cdir := cacheDir()
	includeRoots := []string{
		scriptDir,
		cdir,
	}

	for _, libName := range cfg.Libs {
		includeRoots = append(includeRoots, filepath.Join(cdir, libName))
	}
	optimizer.SetIncludeRoots(includeRoots)

	l := lexer.NewLexer(code)
	p := parser.NewParser(l)
	program := p.ParseProgram()
	for _, stmt := range program.Statements {
		if inc, ok := stmt.(*ast.IncludeStatement); ok && inc.Namespace != "" {
			if lib, ok := libRegistry[inc.Path]; ok {
				libRegistry[inc.Namespace] = lib
			}
		}
	}
	for _, d := range p.Diagnostics() {
		diags.Add(d)
	}
	if diags.HasErrors() {
		diags.Sort()
		diags.Print(os.Stderr)
		return
	}

	optimizedProgram := optimizer.OptimizeAST(program, filepath.Dir(scriptPath))

	comp := compiler.NewCompiler()
	comp.CompileProgram(optimizedProgram)

	if diags := comp.Diagnostics(); len(diags) > 0 {
		for _, d := range diags {
			fmt.Fprintf(os.Stderr, "%s: error: %s\n", scriptPath, d)
		}
		os.Exit(1)
	}

	protos := optimizer.OptimizeBytecode(comp.Protos())

	for _, d := range bytecode.ValidateProtos(protos, scriptPath) {
		diags.Add(d)
	}
	if diags.HasErrors() {
		diags.Sort()
		diags.Print(os.Stderr)
		return
	}

	stepLimit := cfg.Limit
	if stepLimit == 0 {
		stepLimit = 50000000
	}
	memLimit := cfg.Mem * 1024 * 1024

	for i, arg := range os.Args {
		if arg == "--limit" && i+1 < len(os.Args) {
			var v int64
			if _, err := fmt.Sscanf(os.Args[i+1], "%d", &v); err == nil {
				stepLimit = v
			}
		}
	}

	for i, arg := range os.Args {
		if arg == "--mem" && i+1 < len(os.Args) {
			var v int64
			if _, err := fmt.Sscanf(os.Args[i+1], "%d", &v); err == nil {
				memLimit = v * 1024 * 1024
			}
		}
	}

	maxDepth := cfg.MaxDepth
	if maxDepth == 0 {
		maxDepth = 10000
	}
	machine := vm.NewVM(protos, libRegistry, stepLimit, memLimit)
	machine.SetMaxDepth(maxDepth)

	for _, libName := range cfg.Libs {
		libDir := filepath.Join(cdir, libName)
		entries, _ := os.ReadDir(libDir)
		for _, e := range entries {
			if NativeLib(e.Name()) {
				path := filepath.Join(libDir, e.Name())
				machine.AutoLoadFFI(path)
			}
		}
	}

	result := machine.Run(protos[0], nil)

	if !result.IsNil() {
		fmt.Printf("Result: %v\n", result.String())
	}
}

func dumpProtos(protos []*bytecode.FunctionProto) {
	for i, p := range protos {
		fmt.Printf("\n--- proto[%d] %q (params=%d, locals=%d, maxreg=%d, code=%d, consts=%d) ---\n",
			i, p.Name, p.NumParams, p.NumLocals, p.MaxReg, len(p.Code), len(p.Constants))
		for pc, ins := range p.Code {
			fmt.Printf("  %3d: %-14v A=%-3d B=%-3d C=%-3d Imm=%-6d K=%-3d\n",
				pc, ins.Op.String(), ins.A, ins.B, ins.C, ins.Imm, ins.K)
		}
	}
}

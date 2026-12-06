package engine

func builtinModuleSource(specifier string, runtime *moduleRuntime) (ModuleSource, bool) {
	var exports map[string]interface{}
	switch specifier {
	case "std:math":
		exports = map[string]interface{}{"math": mathModule()}
	case "std:fs":
		exports = map[string]interface{}{"fs": filesystemModule()}
	case "std:path":
		exports = map[string]interface{}{"path": pathModule()}
	case "std:json":
		exports = map[string]interface{}{"json": jsonModule()}
	case "std:string":
		exports = map[string]interface{}{"string": stringModule()}
	case "std:uuid":
		exports = map[string]interface{}{"uuid": uuidModule()}
	case "std:regex":
		exports = map[string]interface{}{"regex": regexModule()}
	case "std:base64":
		exports = map[string]interface{}{"base64": base64Module()}
	case "std:env":
		exports = map[string]interface{}{"env": environmentModule()}
	case "std:time":
		exports = map[string]interface{}{"time": timeModule()}
	case "std:os":
		exports = map[string]interface{}{"os": osModule(runtime)}
	case "std:sqlite":
		exports = map[string]interface{}{"sqlite": sqliteModule(runtime)}
	case "std:mail":
		exports = map[string]interface{}{"mail": mailModule()}
	case "std:http":
		exports = map[string]interface{}{
			"HttpReq":    httpReqBuiltin,
			"HttpServer": httpServerBuiltin(runtime),
		}
	case "std:HttpReq":
		exports = map[string]interface{}{"HttpReq": httpReqBuiltin}
	case "std:httpServer":
		exports = map[string]interface{}{"HttpServer": httpServerBuiltin(runtime)}
	default:
		return ModuleSource{}, false
	}
	return ModuleSource{
		ID:            "builtin:" + specifier,
		Path:          specifier,
		NativeExports: exports,
	}, true
}

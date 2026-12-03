package check

// The streaming & realtime built-ins (Requirements 18–21, design §4.13),
// added by task 9.0. codegen/realtime.go has their signatures and rejects
// them in classic mode.
var realtimeBuiltins = []string{
	"SSESTART", "SSESEND", "SSEHOLD", "CONNECTED",
	"SUBSCRIBE", "UNSUBSCRIBE", "PUBLISH",
	"SSEEVENTS", "STREAMREQUEST",
	"STREAMSTART", "STREAMWRITE", "STREAMLINE",
	"FETCHOPEN", "FETCHNEXT", "FETCHCLOSE",
	"WSACCEPT", "WSRECEIVE", "WSSEND", "WSCLOSE", "WSID",
	"WSCONNECT", "WSCLIENTSEND", "WSCLIENTRECEIVE", "WSCLIENTCLOSE",
}

func init() {
	for _, name := range realtimeBuiltins {
		builtins[name] = true
	}
}
